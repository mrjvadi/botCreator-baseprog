package news

type googleNewsProvider struct{ *rssProvider }

func (p *googleNewsProvider) Name() string { return "google:" + p.feed.ID }
