// Command ocr_agent classifies document images with a vision model and
// files them per configured task. Commands live in cmd/, domain logic in svc/.
package main

import (
	"context"
	_ "embed"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/bizshuk/agentsdk/provider/usagemetric"
	"github.com/bizshuk/gosdk/v2/cmd/config"
	gosdkconfig "github.com/bizshuk/gosdk/v2/config"
	"github.com/bizshuk/ocr_agent/cmd"
	"github.com/spf13/viper"
)

// defaultSettings is the lowest config layer (so metric_url and the sample
// tasks apply until settings.json overrides them) and what
// `ocr_agent config default` writes into ~/.config/ocr_agent/settings.json.
//
//go:embed config/example/settings.example.json
var defaultSettings []byte

// defaultEnv is what `ocr_agent config default` writes into
// ~/.config/ocr_agent/.env: the PDF password variable names, values left empty.
//
//go:embed config/example/.env.example
var defaultEnv []byte

func main() {
	gosdkconfig.Default(gosdkconfig.WithAppName(cmd.APP_NAME), gosdkconfig.WithDefaultValue(string(defaultSettings)))
	config.MustRegisterDefault("settings.json", defaultSettings)
	config.MustRegisterDefault(".env", defaultEnv)
	// 每次 agentSDK chat 呼叫的 token 與費用都送到 VictoriaMetrics (llm_tokens / llm_cost_usd).
	usagemetric.Install("ocr_agent", viper.GetString("metric_url"))

	// Ctrl-C and SIGTERM cancel the run's context, so an in-flight model
	// request is abandoned instead of stranding a half-processed batch.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := cmd.ExecuteContext(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", cmd.APP_NAME, err)
		os.Exit(1)
	}
}
