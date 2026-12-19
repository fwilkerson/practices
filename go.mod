module github.com/fwilkerson/practices

go 1.27.2

require github.com/google/go-cmp v0.7.0

require (
	golang.org/x/mod v0.43.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/telemetry v0.0.0-20261116191925-e77a43154acb // indirect
	golang.org/x/tools v0.53.0 // indirect
	mvdan.cc/unparam v0.0.0-20261102141913-394cd0a56cd5 // indirect
)

tool (
	github.com/fwilkerson/practices/cmd/agentcheck
	github.com/fwilkerson/practices/cmd/guide
	github.com/fwilkerson/practices/cmd/health
	github.com/fwilkerson/practices/cmd/inspect
	github.com/fwilkerson/practices/cmd/prose
	github.com/fwilkerson/practices/cmd/size
	github.com/fwilkerson/practices/cmd/style
	golang.org/x/tools/cmd/deadcode
	mvdan.cc/unparam
)
