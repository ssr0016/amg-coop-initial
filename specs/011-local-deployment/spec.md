# Local container deployment and continuous integration

Provide reproducible builds for the Go backend and Next.js frontend, and a local Docker Compose stack with persistent PostgreSQL, readiness ordering, and only the storefront exposed on localhost. Supply a placeholder environment template. Keep credentials out of images and version control.

Run backend tests with a fresh PostgreSQL service, vet and build in GitHub Actions. Run both existing browser suites on the standalone Next.js build, each against its own disposable database. Keep cloud deployment, public HTTPS, production secrets, and provider setup subject to the approved hosting configuration.

Acceptance requires valid Compose configuration, successful image builds and a working integrated checkout, plus successful CI jobs when the workflow is run on GitHub.
