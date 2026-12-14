package migrations

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestCatalogUpgradeFromIdentityMigration(t *testing.T) {
	testOrderUpgrade(t, "005_identity.sql")
}

func TestReturnsUpgradeFromCatalogMigration(t *testing.T) {
	testOrderUpgrade(t, "006_catalog_stock_management.sql")
}

func TestItemLevelReturnsUpgradeFromWholeOrderReturns(t *testing.T) {
	testOrderUpgrade(t, "007_cod_returns_refunds.sql")
}

func testOrderUpgrade(t *testing.T, lastMigration string) {
	t.Helper()
	dsn := os.Getenv("MARKET_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set MARKET_TEST_DATABASE_URL to an empty disposable PostgreSQL database")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	schema := fmt.Sprintf("catalog_upgrade_%d", time.Now().UnixNano())
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("CREATE SCHEMA " + schema)
	t.Cleanup(func() {
		cleanupDB, err := sql.Open("pgx", dsn)
		if err != nil {
			t.Error(err)
			return
		}
		defer cleanupDB.Close()
		if _, err := cleanupDB.Exec("DROP SCHEMA " + schema + " CASCADE"); err != nil {
			t.Error(err)
		}
	})
	exec("SET search_path TO " + schema)
	exec("CREATE TABLE schema_migrations (name TEXT PRIMARY KEY)")
	entries, err := migrations.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if name > lastMigration {
			continue
		}
		script, err := migrations.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		exec(string(script))
		exec("INSERT INTO schema_migrations VALUES ($1)", name)
	}
	exec(`
INSERT INTO accounts (id,name,email,password_hash,member_id,role,status)
VALUES ('1f88ddb7-b6cc-4739-b811-0ced6517efe7','Upgrade fixture','upgrade@example.test','fixture','UPGRADE','member','approved');
INSERT INTO carts (account_id,revision) VALUES ('1f88ddb7-b6cc-4739-b811-0ced6517efe7',3);
INSERT INTO cart_items (account_id,product_id,quantity) VALUES ('1f88ddb7-b6cc-4739-b811-0ced6517efe7','rice',2);
INSERT INTO orders (id,account_id,cart_revision,address,total_cents,payment_method,status)
VALUES ('ead34ea2-e324-45a9-8001-7da62bcd01e8','1f88ddb7-b6cc-4739-b811-0ced6517efe7',2,'Fixture address',15000,'cod','confirmed');
INSERT INTO order_items (order_id,product_id,name,price_cents,quantity)
VALUES ('ead34ea2-e324-45a9-8001-7da62bcd01e8','rice','Original rice',15000,1);
UPDATE products SET stock=27 WHERE id='rice';
`)
	var originalCollection time.Time
	if lastMigration >= "006_catalog_stock_management.sql" {
		exec(`
INSERT INTO orders (id,account_id,cart_revision,address,total_cents,payment_method,status,tracking_reference,cash_collected_at)
VALUES ('ead34ea2-e324-45a9-8001-7da62bcd01e9','1f88ddb7-b6cc-4739-b811-0ced6517efe7',1,'Delivered address',16500,'cod','completed','OLD-TRACK',now());
INSERT INTO order_items (order_id,product_id,name,price_cents,quantity)
VALUES ('ead34ea2-e324-45a9-8001-7da62bcd01e9','rice','Delivered rice',16500,1);
`)
		if err := db.QueryRowContext(ctx, "SELECT cash_collected_at FROM orders WHERE tracking_reference='OLD-TRACK'").Scan(&originalCollection); err != nil {
			t.Fatal(err)
		}
	}
	if lastMigration == "007_cod_returns_refunds.sql" {
		exec(`
INSERT INTO return_cases (id,order_id,reason,submitted_at,status,version)
VALUES ('ead34ea2-e324-45a9-8001-7da62bcd01a1','ead34ea2-e324-45a9-8001-7da62bcd01e9','Damaged',now(),'awaiting_reconciliation',3);
INSERT INTO return_refunds (case_id,approved_amount_cents,paid_amount_cents,method,reference,paid_at)
VALUES ('ead34ea2-e324-45a9-8001-7da62bcd01a1',16500,16500,'cash','PRE-UPGRADE',now());
INSERT INTO return_events (case_id,version,actor_id,action,occurred_at,request_id,input,status,evidence)
VALUES ('ead34ea2-e324-45a9-8001-7da62bcd01a1',3,'1f88ddb7-b6cc-4739-b811-0ced6517efe7','record_payment',now(),
        'ead34ea2-e324-45a9-8001-7da62bcd01a2','{}','awaiting_reconciliation','{}');
`)
	}
	for range 2 {
		if err := Run(ctx, db); err != nil {
			t.Fatal(err)
		}
	}
	var stock, price, cartUnits, orderUnits, orderPrice int
	var active bool
	var orderName string
	err = db.QueryRowContext(ctx, `
SELECT p.stock,p.price_cents,p.is_active,c.quantity,i.quantity,i.price_cents,i.name
FROM products p JOIN cart_items c ON c.product_id=p.id JOIN order_items i ON i.product_id=p.id
JOIN orders o ON o.id=i.order_id
WHERE p.id='rice' AND o.status='confirmed' AND o.id='ead34ea2-e324-45a9-8001-7da62bcd01e8'`).Scan(
		&stock, &price, &active, &cartUnits, &orderUnits, &orderPrice, &orderName)
	if err != nil {
		t.Fatal(err)
	}
	if stock != 27 || price != 16500 || !active || cartUnits != 2 || orderUnits != 1 || orderPrice != 15000 || orderName != "Original rice" {
		t.Fatalf("upgrade changed saved data: %d %d %t %d %d %d %q", stock, price, active, cartUnits, orderUnits, orderPrice, orderName)
	}
	var history, inactive int
	if err := db.QueryRowContext(ctx, "SELECT (SELECT count(*) FROM stock_adjustments),(SELECT count(*) FROM products WHERE NOT is_active)").Scan(&history, &inactive); err != nil {
		t.Fatal(err)
	}
	if history != 0 || inactive != 0 {
		t.Fatalf("upgrade left %d adjustments and %d inactive products", history, inactive)
	}
	if lastMigration == "006_catalog_stock_management.sql" {
		var collected time.Time
		var orderStatus, name string
		var orderAmount, lineAmount, cases, refunds, events int
		err := db.QueryRowContext(ctx, `
SELECT o.cash_collected_at,o.status,o.total_cents,i.name,i.price_cents,
       (SELECT count(*) FROM return_cases),(SELECT count(*) FROM return_refunds),(SELECT count(*) FROM return_events)
FROM orders o JOIN order_items i ON i.order_id=o.id WHERE o.tracking_reference='OLD-TRACK'`).
			Scan(&collected, &orderStatus, &orderAmount, &name, &lineAmount, &cases, &refunds, &events)
		if err != nil {
			t.Fatal(err)
		}
		if !collected.Equal(originalCollection) || orderStatus != "completed" || orderAmount != 16500 ||
			name != "Delivered rice" || lineAmount != 16500 || cases+refunds+events != 0 {
			t.Fatalf("return upgrade changed a completed order or created return data")
		}
	}
	if lastMigration == "007_cod_returns_refunds.sql" {
		var status, reference, action string
		var version, amount, items int
		err := db.QueryRowContext(ctx, `
SELECT c.status,c.version,r.paid_amount_cents,r.reference,e.action,(SELECT count(*) FROM return_case_items)
FROM return_cases c JOIN return_refunds r ON r.case_id=c.id JOIN return_events e ON e.case_id=c.id
WHERE c.id='ead34ea2-e324-45a9-8001-7da62bcd01a1'`).Scan(&status, &version, &amount, &reference, &action, &items)
		if err != nil {
			t.Fatal(err)
		}
		if status != "awaiting_reconciliation" || version != 3 || amount != 16500 || reference != "PRE-UPGRADE" || action != "record_payment" || items != 0 {
			t.Fatalf("upgrade changed an existing whole-order return: %s %d %d %s %s %d", status, version, amount, reference, action, items)
		}
	}

}
