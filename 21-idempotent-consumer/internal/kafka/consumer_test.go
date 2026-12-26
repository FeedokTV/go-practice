package kafka_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go-practice/21-idempotent-consumer/internal/kafka"
	pgRepo "go-practice/21-idempotent-consumer/internal/postgres"

	"log"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
	"github.com/twmb/franz-go/pkg/kgo"
)

const brokerAddr = "localhost:29092"

var testPool *pgxpool.Pool

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

func runTests(m *testing.M) int {
	ctx := context.Background()

	kafkaC, err := testcontainers.Run(ctx, "apache/kafka:4.2.1",
		testcontainers.WithExposedPorts("9092/tcp"),
		testcontainers.WithHostConfigModifier(func(hc *container.HostConfig) {
			hc.PortBindings = network.PortMap{
				network.MustParsePort("9092/tcp"): {{HostPort: "29092"}},
			}
		}),
		testcontainers.WithEnv(map[string]string{
			"KAFKA_NODE_ID":                                  "1",
			"KAFKA_PROCESS_ROLES":                            "broker,controller",
			"KAFKA_LISTENERS":                                "PLAINTEXT://0.0.0.0:9092,CONTROLLER://0.0.0.0:9093",
			"KAFKA_ADVERTISED_LISTENERS":                     "PLAINTEXT://" + brokerAddr,
			"KAFKA_CONTROLLER_LISTENER_NAMES":                "CONTROLLER",
			"KAFKA_LISTENER_SECURITY_PROTOCOL_MAP":           "CONTROLLER:PLAINTEXT,PLAINTEXT:PLAINTEXT",
			"KAFKA_CONTROLLER_QUORUM_VOTERS":                 "1@localhost:9093",
			"KAFKA_OFFSETS_TOPIC_REPLICATION_FACTOR":         "1",
			"KAFKA_TRANSACTION_STATE_LOG_REPLICATION_FACTOR": "1",
			"KAFKA_TRANSACTION_STATE_LOG_MIN_ISR":            "1",
			"KAFKA_GROUP_INITIAL_REBALANCE_DELAY_MS":         "0",
			"KAFKA_NUM_PARTITIONS":                           "3",
		}),
		testcontainers.WithWaitStrategy(
			wait.ForLog("Kafka Server started").WithStartupTimeout(time.Minute),
		),
	)
	defer func() {
		if err := testcontainers.TerminateContainer(kafkaC); err != nil {
			log.Printf("terminate kafka: %v", err)
		}
	}()
	if err != nil {
		log.Printf("start kafka: %v", err)
		return 1
	}

	pgC, err := postgres.Run(ctx, "postgres:17-alpine",
		postgres.WithDatabase("test"),
		postgres.WithUsername("test"),
		postgres.WithPassword("test"),
		postgres.WithInitScripts("../../init.sql"),
		postgres.BasicWaitStrategies(),
	)
	defer func() {
		if err := testcontainers.TerminateContainer(pgC); err != nil {
			log.Printf("terminate postgres: %v", err)
		}
	}()
	if err != nil {
		log.Printf("start postgres: %v", err)
		return 1
	}

	dsn, err := pgC.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		log.Printf("postgres dsn: %v", err)
		return 1
	}

	testPool, err = pgxpool.New(ctx, dsn)
	if err != nil {
		log.Printf("connect postgres: %v", err)
		return 1
	}
	defer testPool.Close()

	return m.Run()
}

func TestConsumer_MessageSuccessfullyProceeded(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	suffix := time.Now().UnixNano()
	topic := fmt.Sprintf("service.topups.%d", suffix)
	group := fmt.Sprintf("group-%d", suffix)

	producerClient, err := kgo.NewClient(
		kgo.SeedBrokers(brokerAddr),
		kgo.AllowAutoTopicCreation())
	require.NoError(t, err)
	defer producerClient.Close()

	var accountID string
	require.NoError(t, testPool.QueryRow(ctx,
		`INSERT INTO accounts DEFAULT VALUES RETURNING id`).Scan(&accountID))

	producer := kafka.NewFakeProducer(producerClient, slog.New(slog.DiscardHandler), topic)

	eventID := uuid.NewString()
	require.NoError(t, producer.Produce(ctx, eventID, accountID, 30, 25))

	consumerClient, err := kgo.NewClient(
		kgo.SeedBrokers(brokerAddr),
		kgo.ConsumeTopics(topic),
		kgo.ConsumerGroup(group),
		kgo.DisableAutoCommit())
	require.NoError(t, err)

	defer consumerClient.Close()

	consumer := kafka.NewConsumer(
		slog.New(slog.DiscardHandler),
		consumerClient,
		pgRepo.NewRepository(testPool),
	)

	consumerCtx, stop := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() { done <- consumer.Run(consumerCtx) }()
	defer func() {
		stop()
		if err := <-done; err != nil && !errors.Is(err, context.Canceled) {
			assert.NoError(t, err)
		}
	}()

	require.EventuallyWithT(t, func(c *assert.CollectT) {
		var balance, cents int
		err := testPool.QueryRow(ctx,
			`SELECT balance, cents FROM accounts WHERE id = $1`,
			accountID).Scan(&balance, &cents)
		assert.NoError(c, err)
		assert.Equal(c, 30, balance)
		assert.Equal(c, 25, cents)
	}, 10*time.Second, 100*time.Millisecond)

	var count int
	require.NoError(t, testPool.QueryRow(ctx,
		`SELECT COUNT(*) FROM processed_events WHERE id = $1`,
		eventID).Scan(&count))
	assert.Equal(t, 1, count)

}

func TestConsumer_MalformedMessageGoesToDLQ(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	suffix := time.Now().UnixNano()
	topic := fmt.Sprintf("service.topups.%d", suffix)
	group := fmt.Sprintf("group-%d", suffix)
	key := fmt.Sprintf("acc-%d", suffix)

	producerClient, err := kgo.NewClient(
		kgo.SeedBrokers(brokerAddr),
		kgo.AllowAutoTopicCreation())
	require.NoError(t, err)
	defer producerClient.Close()

	producer := kafka.NewFakeProducer(producerClient, slog.New(slog.DiscardHandler), topic)
	require.NoError(t, producer.ProduceMalformed(ctx, key))

	consumerClient, err := kgo.NewClient(
		kgo.SeedBrokers(brokerAddr),
		kgo.ConsumeTopics(topic),
		kgo.ConsumerGroup(group),
		kgo.AllowAutoTopicCreation(),
		kgo.DisableAutoCommit())
	require.NoError(t, err)
	defer consumerClient.Close()

	consumer := kafka.NewConsumer(
		slog.New(slog.DiscardHandler),
		consumerClient,
		pgRepo.NewRepository(testPool),
	)

	consumerCtx, stop := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() { done <- consumer.Run(consumerCtx) }()
	defer func() {
		stop()
		if err := <-done; err != nil && !errors.Is(err, context.Canceled) {
			assert.NoError(t, err)
		}
	}()

	dlqClient, err := kgo.NewClient(
		kgo.SeedBrokers(brokerAddr),
		kgo.ConsumeTopics("ledger-service.dlq"),
		kgo.AllowAutoTopicCreation())
	require.NoError(t, err)
	defer dlqClient.Close()

	for {
		fetches := dlqClient.PollFetches(ctx)
		require.NoError(t, fetches.Err(), "message did not reach DLQ")

		for _, r := range fetches.Records() {
			if string(r.Key) == key {
				var msg struct {
					Raw    []byte `json:"raw"`
					Reason string `json:"reason"`
					Offset int64  `json:"offset"`
				}
				require.NoError(t, json.Unmarshal(r.Value, &msg))

				assert.Equal(t, `{"id": "broken",`, string(msg.Raw))
				assert.Equal(t, "marshal error", msg.Reason)
				return
			}
		}
	}
}

var errCrash = errors.New("simulated crash")

type crashClient struct{ *kgo.Client }

func (crashClient) CommitRecords(context.Context, ...*kgo.Record) error {
	return errCrash
}

func TestConsumer_RestartBeforeOffsetCommitAppliesOnce(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	suffix := time.Now().UnixNano()
	topic := fmt.Sprintf("service.topups.%d", suffix)
	group := fmt.Sprintf("group-%d", suffix)
	logger := slog.New(slog.DiscardHandler)
	repo := pgRepo.NewRepository(testPool)

	var accountID string
	require.NoError(t, testPool.QueryRow(ctx,
		`INSERT INTO accounts DEFAULT VALUES RETURNING id`).Scan(&accountID))

	producerClient, err := kgo.NewClient(
		kgo.SeedBrokers(brokerAddr),
		kgo.AllowAutoTopicCreation())
	require.NoError(t, err)
	defer producerClient.Close()

	producer := kafka.NewFakeProducer(producerClient, logger, topic)
	require.NoError(t, producer.Produce(ctx, uuid.NewString(), accountID, 30, 25))

	newClient := func() *kgo.Client {
		cl, err := kgo.NewClient(
			kgo.SeedBrokers(brokerAddr),
			kgo.ConsumeTopics(topic),
			kgo.ConsumerGroup(group),
			kgo.DisableAutoCommit())
		require.NoError(t, err)
		return cl
	}

	first := newClient()
	err = kafka.NewConsumer(logger, crashClient{first}, repo).Run(ctx)
	first.Close()
	require.ErrorIs(t, err, errCrash)

	event2ID := uuid.NewString()
	require.NoError(t, producer.Produce(ctx, event2ID, accountID, 10, 0))

	second := newClient()
	defer second.Close()

	consumerCtx, stop := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() { done <- kafka.NewConsumer(logger, second, repo).Run(consumerCtx) }()
	defer func() { stop(); <-done }()

	require.EventuallyWithT(t, func(c *assert.CollectT) {
		var count int
		err := testPool.QueryRow(ctx,
			`SELECT COUNT(*) FROM processed_events WHERE id = $1`,
			event2ID).Scan(&count)
		assert.NoError(c, err)
		assert.Equal(c, 1, count)
	}, 15*time.Second, 100*time.Millisecond)

	var balance, cents int
	require.NoError(t, testPool.QueryRow(ctx,
		`SELECT balance, cents FROM accounts WHERE id = $1`,
		accountID).Scan(&balance, &cents))
	assert.Equal(t, 40, balance)
	assert.Equal(t, 25, cents)
}
