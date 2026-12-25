package kafkamechanics_test

import (
	"context"
	"fmt"
	"log"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"
)

const brokerAddr = "localhost:29092"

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

	return m.Run()
}

func TestConsumers_FourConsumersOneIdleWithThreePartitions(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	suffix := time.Now().UnixNano()
	topic := fmt.Sprintf("oneidle-events-%d", suffix)
	group := fmt.Sprintf("group-%d", suffix)

	adminClient, err := kgo.NewClient(kgo.SeedBrokers(brokerAddr))
	require.NoError(t, err)

	t.Cleanup(adminClient.Close)
	admin := kadm.NewClient(adminClient)

	_, err = admin.CreateTopic(ctx, 3, 1, nil, topic)
	require.NoError(t, err)

	for range 4 {
		cl, err := kgo.NewClient(
			kgo.SeedBrokers(brokerAddr),
			kgo.ConsumeTopics(topic),
			kgo.ConsumerGroup(group),
		)
		require.NoError(t, err)
		t.Cleanup(cl.Close)
	}

	require.Eventually(t, func() bool {
		groups, err := admin.DescribeGroups(ctx, group)
		if err != nil {
			return false
		}
		g := groups[group]
		if g.State != "Stable" || len(g.Members) != 4 {
			return false
		}

		var partitions []int32
		var assigns []int
		for _, member := range g.Members {
			assignedPartitions := 0
			if a, ok := member.Assigned.AsConsumer(); ok {
				for _, t := range a.Topics {
					assignedPartitions += len(t.Partitions)
					partitions = append(partitions, t.Partitions...)
				}
			}
			assigns = append(assigns, assignedPartitions)
		}

		wantAssigns := []int{0, 1, 1, 1}
		wantPartitions := []int32{0, 1, 2}

		slices.Sort(assigns)
		slices.Sort(partitions)

		return slices.Equal(wantAssigns, assigns) &&
			slices.Equal(wantPartitions, partitions)

	}, 20*time.Second, 200*time.Millisecond)
}
