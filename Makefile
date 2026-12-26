.PHONY: api-setup api web admin ios test

api-setup: ## Fetch the Go modules and generate the GraphQL code
	cd api && go mod tidy && go tool gqlgen generate && go mod tidy

api: ## http://127.0.0.1:8080, with sample member "sam"
	cd api && APP_ENV=development go run ./cmd/server

web: ## http://localhost:5173
	cd web && npm install && npm run dev

admin: ## http://localhost:5174
	cd admin && npm install && npm run dev

ios: ## Needs a Mac with Xcode and XcodeGen
	cd ios && xcodegen generate && open MatesParking.xcodeproj

test:
	cd api && go vet ./... && go test ./...
	cd web && npm run build
	cd admin && npm run build
