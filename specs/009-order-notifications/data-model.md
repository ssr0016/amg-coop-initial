# Data Model

`email_notifications` stores one immutable request per event key. `event_key` is unique, `recipient`, `subject`, and `body` are required, and `state` is pending, accepted, or failed. `attempts` is nonnegative. `next_attempt_at` schedules retries, `finished_at` records a terminal outcome, and `last_error` contains only a sanitized failure code.

`local_email_inbox` is the controlled test delivery store. `event_key` is unique and the accepted recipient, subject and body are immutable. Its independent acceptance transaction survives worker restart and a lost acceptance response.
