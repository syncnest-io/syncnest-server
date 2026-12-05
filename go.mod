module github.com/syncnest-io/syncnest-server

go 1.27.3

require (
	connectrpc.com/connect/v2 v2.0.0
	github.com/DATA-DOG/go-sqlmock v1.5.2
	github.com/alicebob/miniredis/v2 v2.35.0
	github.com/caarlos0/env/v8 v8.0.0
	github.com/golang-jwt/jwt/v5 v5.3.0
	github.com/golang/mock v1.6.0
	github.com/pelletier/go-toml/v2 v2.4.3
	github.com/redis/go-redis/v9 v9.17.2
	github.com/samber/do/v2 v2.1.0
	github.com/samber/lo v1.53.0
	github.com/spf13/cobra v1.10.2
	github.com/subosito/gotenv v1.6.0
	golang.org/x/crypto v0.58.0
	golang.org/x/sync v0.25.0
	google.golang.org/protobuf v1.36.12
	gorm.io/driver/mysql v1.6.0
	gorm.io/gorm v1.31.2
)

require (
	filippo.io/edwards25519 v1.1.0 // indirect
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/dgryski/go-rendezvous v0.0.0-20200823014737-9f7001d12a5f // indirect
	github.com/fsnotify/fsnotify v1.5.1 // indirect
	github.com/go-sql-driver/mysql v1.8.1 // indirect
	github.com/inconshreveable/mousetrap v1.1.0 // indirect
	github.com/jinzhu/inflection v1.0.0 // indirect
	github.com/jinzhu/now v1.1.5 // indirect
	github.com/mitchellh/go-ps v1.0.0 // indirect
	github.com/samber/go-type-to-string v1.8.0 // indirect
	github.com/silenceper/gowatch v1.5.3 // indirect
	github.com/silenceper/log v0.0.0-20171204144354-e5ac7fa8a76a // indirect
	github.com/spf13/pflag v1.0.9 // indirect
	github.com/yuin/gopher-lua v1.1.1 // indirect
	golang.org/x/sys v0.49.0 // indirect
	golang.org/x/text v0.43.0 // indirect
	gopkg.in/yaml.v1 v1.0.0-20140924161607-9f9df34309c0 // indirect
)

tool (
	github.com/silenceper/gowatch
	google.golang.org/protobuf/cmd/protoc-gen-go
)
