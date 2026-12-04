package postgresfromgo_test

import (
	"context"
	"errors"
	postgresfromgo "go-practice/12-postgres-from-go"
	"log"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

var testPool *pgxpool.Pool
var repository *postgresfromgo.Repository

func fetchPaymentByOrder(t *testing.T, orderID string) (postgresfromgo.Payment, error) {
	t.Helper()

	var payment postgresfromgo.Payment
	err := testPool.QueryRow(t.Context(),
		`SELECT id, user_id, order_id, fee, is_successfull
		FROM payments
		WHERE order_id = $1`,
		orderID,
	).Scan(&payment.ID, &payment.UserID, &payment.OrderID, &payment.Fee, &payment.IsSuccessfull)

	return payment, err
}

func fetchPaymentsByUser(t *testing.T, userID string) ([]postgresfromgo.Payment, error) {
	t.Helper()

	rows, err := testPool.Query(t.Context(),
		`SELECT id, user_id, order_id, fee, is_successfull
		FROM payments
		WHERE user_id = $1
		ORDER BY id`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var payments []postgresfromgo.Payment
	for rows.Next() {
		var p postgresfromgo.Payment
		if err := rows.Scan(&p.ID, &p.UserID, &p.OrderID, &p.Fee, &p.IsSuccessfull); err != nil {
			return nil, err
		}
		payments = append(payments, p)
	}

	return payments, rows.Err()
}

// newUser inserts a fresh user and returns its id
func newUser(t *testing.T) string {
	t.Helper()

	var id string
	err := testPool.QueryRow(t.Context(),
		`INSERT INTO users (id, username, password_hash)
		VALUES (gen_random_uuid(), 'test-user-' || substr(md5(random()::text), 1, 8), 'test-hash')
		RETURNING id::text`,
	).Scan(&id)
	if err != nil {
		t.Fatalf("cannot create user: %v", err)
	}

	return id
}

func TestMain(m *testing.M) {
	ctx := context.Background()

	dsn, ok := os.LookupEnv("TEST_DB_DSN")
	if !ok {
		log.Println("cannot find TEST_DB_DSN in env variables, skipping tests for 12")
		os.Exit(0)
	}

	var err error

	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		log.Fatalf("Unable to parse DSN: %v", err)
	}

	config.MaxConns = 10
	testPool, err = pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		log.Fatalf("cannot open test pool: %v", err)
	}

	repository = postgresfromgo.NewRepository(testPool)

	code := m.Run()

	if testPool.Stat().AcquiredConns() > 0 {
		log.Fatalf("there are still acquired connections: %d", testPool.Stat().AcquiredConns())
	}

	testPool.Close()

	os.Exit(code)
}

func TestCreateOrder_EmptyUserID(t *testing.T) {
	order, err := repository.CreateOrder(t.Context(), "", 10, 4, 1)
	if err == nil {
		t.Fatal("expected error for empty user id, got nil")
	}
	if order.ID != "" {
		t.Errorf("expected empty order, got id: %s", order.ID)
	}
}

func TestCreateOrder_NegativePrice(t *testing.T) {
	order, err := repository.CreateOrder(t.Context(), "user-1", -1, 4, 1)
	if err == nil {
		t.Fatal("expected error for negative price, got nil")
	}
	if order.ID != "" {
		t.Errorf("expected empty order, got id: %s", order.ID)
	}
}

func TestCreateOrder_ZeroItems(t *testing.T) {
	order, err := repository.CreateOrder(t.Context(), "user-1", 10, 0, 1)
	if err == nil {
		t.Fatal("expected error for zero items, got nil")
	}
	if order.ID != "" {
		t.Errorf("expected empty order, got id: %s", order.ID)
	}
}

func TestCreateOrder_NegativeItems(t *testing.T) {
	order, err := repository.CreateOrder(t.Context(), "user-1", 10, -1, 1)
	if err == nil {
		t.Fatal("expected error for negative items, got nil")
	}
	if order.ID != "" {
		t.Errorf("expected empty order, got id: %s", order.ID)
	}
}

func TestCreateOrder_NegativeFee(t *testing.T) {
	order, err := repository.CreateOrder(t.Context(), "user-1", 10, 4, -1)
	if err == nil {
		t.Fatal("expected error for negative fee, got nil")
	}
	if order.ID != "" {
		t.Errorf("expected empty order, got id: %s", order.ID)
	}
}

func TestCreateAndGetOrder(t *testing.T) {
	userID := newUser(t)

	order, err := repository.CreateOrder(t.Context(), userID, 10, 4, 0)
	if err != nil {
		t.Fatalf("unexpected error on creating order: %v", err)
	}

	if order.ID == "" {
		t.Error("expected order id, got nil")
	}

	if order.Price != 10 {
		t.Errorf("expected price: 10, got %d", order.Price)
	}

	if order.Items != 4 {
		t.Errorf("expected price: 4, got: %d", order.Items)
	}

	fetched, err := repository.GetOrder(t.Context(), order.ID)
	if err != nil {
		t.Fatalf("unexpected error while fetching order: %v", err)
	}

	if fetched.ID != order.ID {
		t.Errorf("expected id: %s, got: %s", order.ID, fetched.ID)
	}

	if fetched.Price != order.Price {
		t.Errorf("expected price: %d, got: %d", order.Price, fetched.Price)
	}

	if fetched.Items != order.Items {
		t.Errorf("expected items: %d, got: %d", order.Items, fetched.Items)
	}

	payment, err := fetchPaymentByOrder(t, order.ID)
	if err != nil {
		t.Fatalf("unexpected error on fetching payment: %v", err)
	}

	if payment.ID == "" {
		t.Error("expected payment id, got empty")
	}

	if payment.OrderID != order.ID {
		t.Errorf("want order id: %q, got: %q", order.ID, payment.OrderID)
	}

	if payment.IsSuccessfull != true {
		t.Errorf("want is successfull: true, got: %t", payment.IsSuccessfull)

	}

}

func TestGetOrder_CancelContext(t *testing.T) {
	userID := newUser(t)
	order, err := repository.CreateOrder(t.Context(), userID, 10, 4, 0)
	if err != nil {
		t.Fatalf("unexpected error on creating order: %v", err)
	}

	queryCtx, cancel := context.WithCancel(t.Context())
	defer cancel()

	cancel()

	fetched, err := repository.GetOrder(queryCtx, order.ID)
	if err == nil {
		t.Fatal("expected error, got nil")
	}

	// We have only one sentinel error so we expect that its not that
	if errors.Is(err, postgresfromgo.ErrNotFound) {
		t.Errorf("expected canceled context error, got %v", err)
	}

	if fetched.ID != "" {
		t.Errorf("expected empty id, got: %s", fetched.ID)
	}

}

func TestGetOrder_NonExistentID(t *testing.T) {
	order, err := repository.GetOrder(t.Context(), "27de8233-0b86-42fa-b215-c48498221c31")
	if err == nil {
		t.Fatal("expected error for non existent id, got nil")
	}
	if !errors.Is(err, postgresfromgo.ErrNotFound) {
		t.Errorf("expected not found error, got: %v", err)
	}

	if order.ID != "" {
		t.Errorf("expected nil id, got: %s", order.ID)
	}
}

func TestListOrdersByUser_EmptyUserID(t *testing.T) {
	orders, err := repository.ListOrdersByUser(t.Context(), "")
	if err == nil {
		t.Fatal("expected error for empty user id, got nil")
	}
	if orders != nil {
		t.Errorf("expected nil orders, got %v", orders)
	}
}

func TestListOrdersByUser_NoOrders(t *testing.T) {
	userID := newUser(t)
	orders, err := repository.ListOrdersByUser(t.Context(), userID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if orders == nil {
		t.Error("expected 0 orders, got nil")
	}
	if len(orders) != 0 {
		t.Errorf("expected 0 orders, got %d", len(orders))
	}
}

func TestListOrdersByUser(t *testing.T) {
	userID := newUser(t)

	inputs := []struct{ price, items int }{
		{10, 1},
		{20, 2},
		{30, 3},
	}

	created := make([]postgresfromgo.Order, 0, len(inputs))
	for _, in := range inputs {
		o, err := repository.CreateOrder(t.Context(), userID, in.price, in.items, 0)
		if err != nil {
			t.Fatalf("cannot create order: %v", err)
		}
		created = append(created, o)
	}

	// an order for another user must not leak into the result
	if _, err := repository.CreateOrder(t.Context(), newUser(t), 99, 9, 0); err != nil {
		t.Fatalf("cannot create foreign order: %v", err)
	}

	orders, err := repository.ListOrdersByUser(t.Context(), userID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(orders) != len(created) {
		t.Fatalf("expected %d orders, got %d", len(created), len(orders))
	}

	for i, got := range orders {
		want := created[len(created)-1-i] // newest first

		if got.ID != want.ID {
			t.Errorf("order[%d]: expected id %s, got %s", i, want.ID, got.ID)
		}
		if got.UserID != userID {
			t.Errorf("order[%d]: expected user id %s, got %s", i, userID, got.UserID)
		}
		if got.Price != want.Price {
			t.Errorf("order[%d]: expected price %d, got %d", i, want.Price, got.Price)
		}
		if got.Items != want.Items {
			t.Errorf("order[%d]: expected items %d, got %d", i, want.Items, got.Items)
		}
		if i > 0 && got.CreatedAt.After(orders[i-1].CreatedAt) {
			t.Errorf("order[%d] is newer than order[%d]: not sorted DESC", i, i-1)
		}
	}
}

func TestCreateOrder_NonExistantUser(t *testing.T) {
	_, err := repository.CreateOrder(t.Context(), "439c4520-5936-4641-b14b-3c92733d1963", 10, 4, 0)
	if err == nil {
		t.Fatalf("want error on creating order, got nil")
	}

	orders, err := repository.ListOrdersByUser(t.Context(), "439c4520-5936-4641-b14b-3c92733d1963")
	if err != nil {
		t.Fatalf("want nil err for list orders, got: %v", err)
	}

	if len(orders) > 0 {
		t.Errorf("want len orders 0, got: %d", len(orders))
	}

	payments, err := fetchPaymentsByUser(t, "439c4520-5936-4641-b14b-3c92733d1963")
	if err != nil {
		t.Fatalf("want nil err for fetching payments, got: %v", err)
	}

	if len(payments) > 0 {
		t.Errorf("want len payments 0, got: %d", len(orders))

	}
}
