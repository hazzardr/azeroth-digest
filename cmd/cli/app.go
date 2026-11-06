package cli

type App struct {
	Serve   ServeCommand   `cmd:"" help:"Run the Discord bot, the HTTP server, and the hourly auction house scrape."`
	Bot     BotCommand     `cmd:"" help:"Perform discord actions."`
	Pricing PricingCommand `cmd:"" help:"Perform pricing actions."`
	Digest  DigestCommand  `cmd:"" help:"Digest DM actions."`
}
