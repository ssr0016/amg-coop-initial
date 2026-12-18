# Account password recovery

An approved account holder may request a password reset by email. Return the same acknowledgment for existing and unknown email addresses. Apply request throttling per account and caller, use the configured browser origin, and place the reset token in the URL fragment so it is excluded from HTTP request URLs. Deliver only when email delivery is configured.

Reset links expire after 30 minutes, can be used once, and are superseded by newer accepted requests. Persist only a hash of the reset token in the reset record and encrypt its queued email body using a purpose-specific key derived from the configured signing key. Never log reset tokens. Completing a reset replaces the password and revokes all existing browser and API sessions in one transaction. A credential version prevents an in-flight login using the old password from saving a new session after a reset.

Acceptance includes a generic unknown-account response, request throttling, delivery via the controlled local inbox, successful reset, rejection of token reuse and expired links, and rejection of old passwords and sessions.
