module github.com/org/ai-tools-hub/cli/kai

go 1.23

require (
	github.com/org/ai-tools-hub/packages/go-common v0.0.0-00010101000000-000000000000
	github.com/pelletier/go-toml/v2 v2.2.3
	github.com/spf13/cobra v1.8.1
)

require (
	github.com/inconshreveable/mousetrap v1.1.0 // indirect
	github.com/spf13/pflag v1.0.5 // indirect
)

replace github.com/org/ai-tools-hub/packages/go-common => ../../packages/go-common
