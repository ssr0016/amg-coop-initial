package rest

import (
	"context"
	"database/sql"
	"fmt"

	"amg-ecommerce/backend/pkg/notifications"
)

func (s *Server) queueOrderNotification(ctx context.Context, tx *sql.Tx, orderID, event, detail string) error {
	var recipient string
	var total int64
	if err := tx.QueryRowContext(ctx, `SELECT a.email,o.total_cents FROM orders o JOIN accounts a ON a.id=o.account_id WHERE o.id=$1`, orderID).Scan(&recipient, &total); err != nil {
		return fmt.Errorf("read order notification details: %w", err)
	}
	body := fmt.Sprintf("%s\n\nOrder: %s\n", detail, orderID)
	subject := "AMG Co-op Market order update"
	if event == "order-confirmed" {
		subject = "AMG Co-op Market order confirmation"
		body += fmt.Sprintf("Total: PHP %d.%02d\nPayment method: Cash on delivery (COD)\nPayment is due on delivery.\n", total/100, total%100)
	}
	return notifications.Queue(ctx, tx, notifications.Message{
		Key:       event + "/" + orderID,
		Recipient: recipient,
		Subject:   subject,
		Body:      body + "\nView your order: " + s.origin + "/orders\n",
	})
}
