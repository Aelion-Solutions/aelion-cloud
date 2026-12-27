module github.com/Aelion-Solutions/aelion-cloud/daemon

go 1.26.1

require (
	connectrpc.com/connect v1.20.0
	github.com/Aelion-Solutions/aelion-cloud/gen/go v0.0.0
	github.com/Aelion-Solutions/aelion-cloud/pkg/updater v0.0.0
	github.com/google/uuid v1.6.0
	github.com/joho/godotenv v1.5.1
	github.com/kardianos/service v1.2.4
	github.com/pelletier/go-toml/v2 v2.4.3
	github.com/pkg/sftp v1.13.11
	golang.org/x/crypto v0.55.0
	golang.org/x/net v0.58.0
	golang.org/x/sys v0.47.0
	google.golang.org/protobuf v1.36.12
	gopkg.in/yaml.v3 v3.0.1
)

require (
	github.com/kr/fs v0.1.0 // indirect
	github.com/kr/pretty v0.3.0 // indirect
	github.com/rogpeppe/go-internal v1.14.1 // indirect
	golang.org/x/text v0.41.0 // indirect
	gopkg.in/check.v1 v1.0.0-20201130134442-10cb98267c6c // indirect
)

replace (
	github.com/Aelion-Solutions/aelion-cloud/gen/go => ../gen/go
	github.com/Aelion-Solutions/aelion-cloud/pkg/updater => ../pkg/updater
)
