.PHONY: api-setup db api web admin ios test

DB ?= postgres://mates:mates@127.0.0.1:5432/mates

api-setup: ## Fetch the Go modules and generate the GraphQL code
	cd api && go mod tidy && go tool gqlgen generate && go mod tidy

db: ## Postgres in Docker
	docker compose up -d --wait

api: ## http://127.0.0.1:8080, with sample member "sam"
	cd api && APP_ENV=development DATABASE_URL=$(DB) go run ./cmd/server

web: ## http://localhost:5173
	cd web && npm install && npm run dev

admin: ## http://localhost:5174
	cd admin && npm install && npm run dev

ios: ## Needs a Mac with Xcode and XcodeGen
	cd ios && xcodegen generate && open MatesParking.xcodeproj

test: ## Needs `make db` first
	cd api && go vet ./... && TEST_DATABASE_URL=$(DB) go test ./...
	cd web && npm run build
	cd admin && npm run build
