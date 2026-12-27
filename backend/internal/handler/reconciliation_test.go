package handler

import (
	"database/sql"
	"os"
	"testing"

	"rentease/internal/model"
	"rentease/migrations"
)

func TestOperatorReconciliationDB(t *testing.T) {
	dsn := os.Getenv("FACTOR_TEST_DSN")
	if dsn == "" {
		t.Skip("requires the isolated operator test database")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var schema string
	if db.QueryRow("SELECT DATABASE()").Scan(&schema) != nil || schema != "rent_factor_test" {
		t.Fatal("unexpected schema")
	}
	if err = migrations.Platform(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RENT_SIMULATE_PAYMENTS", "1")
	tx, err := db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	exec := func(query string, values ...any) {
		t.Helper()
		if _, err := tx.Exec(query, values...); err != nil {
			t.Fatal(err)
		}
	}
	invalid := func(message string, fn func()) {
		t.Helper()
		defer func() {
			if got := recover(); got != model.Invalid(message) {
				t.Fatalf("expected %q, got %v", message, got)
			}
		}()
		fn()
	}
	org, id := model.Uid(), model.Uid()
	exec("INSERT INTO organizations(id,name,settings) VALUES(?,'fixture',JSON_OBJECT())", org)
	exec("INSERT INTO service_orders(id,organization_id,request_key,tier,price,amount,status,starts,ends) VALUES(?,?,?,1,100,100,'已支付',NOW(),NOW()+INTERVAL 1 DAY)", id, org, model.Uid())
	request := operatorInput{ID: id}
	a := account{tx: tx}
	audits := 0
	refund := func() {
		a.commerceAdmin("refund", request, func(op, target string) {
			if op != "模拟退款" || target != id {
				t.Fatal("unexpected audit")
			}
			audits++
		})
	}
	verify := func(status, issue string, count int) {
		t.Helper()
		report := reconcileOrders(tx, request)
		if report.Checked != 1 || len(report.Items) != 1 || report.Items[0].Status != status || report.Items[0].Issue != issue {
			t.Fatalf("expected %s %s, got %+v", status, issue, report)
		}
		var n int
		if tx.QueryRow("SELECT COUNT(*) FROM service_transactions WHERE order_id=? AND kind='模拟退款'", id).Scan(&n) != nil || n != count || audits != count {
			t.Fatal("unexpected number of refunds or audit entries")
		}
	}
	const blocked = "订单与流水不符，请先逐单核对"
	invalid(blocked, refund)
	verify("已支付", "缺少支付流水", 0)
	exec("INSERT INTO service_transactions(id,order_id,kind,amount) VALUES(?,?,'模拟支付',99)", model.Uid(), id)
	invalid(blocked, refund)
	verify("已支付", "支付金额不符", 0)
	exec("UPDATE service_transactions SET amount=100 WHERE order_id=?", id)
	// The order and payment can agree even when a discount is incorrect.
	// A disabled campaign still explains historical redemptions.
	code := model.Uid()
	exec("INSERT INTO promotions(code,discount,capacity,used,expires,enabled) VALUES(?,10,1,1,NOW(),0)", code)
	exec("UPDATE service_orders SET coupon=?,price=120 WHERE id=?", code, id)
	invalid(blocked, refund)
	verify("已支付", "优惠金额不符", 0)
	exec("UPDATE service_orders SET price=110 WHERE id=?", id)
	invalid(blocked, refund)
	verify("已支付", "优惠核销不符", 0)
	exec("INSERT INTO promotion_uses(code,organization_id,order_id) VALUES(?,?,?)", code, org, id)
	exec("UPDATE service_orders SET coupon='',price=100 WHERE id=?", id)
	invalid(blocked, refund)
	verify("已支付", "存在多余优惠核销", 0)
	exec("UPDATE service_orders SET coupon=?,price=110 WHERE id=?", code, id)
	verify("已支付", "", 0)
	refund()
	refund()
	verify("已退款", "", 1)
	exec("UPDATE service_transactions SET amount=-50 WHERE order_id=? AND kind='模拟退款'", id)
	verify("已退款", "退款金额不符", 1)
	exec("UPDATE service_transactions SET kind='未知类型' WHERE order_id=? AND kind='模拟支付'", id)
	verify("已退款", "存在未知流水类型", 1)
}
