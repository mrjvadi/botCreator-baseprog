package news

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"
)

func (e *Extractor) allowedByRobotsURL(ctx context.Context, raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	return e.allowedByRobots(ctx, u)
}

func (e *Extractor) allowedByRobots(ctx context.Context, articleURL *url.URL) bool {
	origin := articleURL.Scheme + "://" + articleURL.Host
	e.mu.Lock()
	cached, ok := e.robots[origin]
	e.mu.Unlock()
	if ok && cached.failed && time.Since(cached.fetched) < 5*time.Minute {
		return false
	}
	if ok && !cached.failed && time.Since(cached.fetched) < 24*time.Hour {
		return cached.rules.Allowed(robotsPath(articleURL), e.userAgent)
	}
	robotsURL := origin + "/robots.txt"
	resp, err := e.http.Get(ctx, robotsURL, 512<<10)
	if err != nil {
		var statusErr httpStatusError
		if errors.As(err, &statusErr) && (statusErr.Status == 404 || statusErr.Status == 410) {
			rules := robotsRules{groups: make(map[string][]robotsRule)}
			e.cacheRobots(origin, rules)
			return true
		}
		e.cacheRobotsEntry(origin, robotsCacheEntry{fetched: time.Now(), failed: true})
		return false
	}
	rules := parseRobots(string(resp.Body))
	e.cacheRobots(origin, rules)
	return rules.Allowed(robotsPath(articleURL), e.userAgent)
}

func (e *Extractor) cacheRobots(origin string, rules robotsRules) {
	e.cacheRobotsEntry(origin, robotsCacheEntry{fetched: time.Now(), rules: rules})
}

// cacheRobotsEntry bounds the cache at 256 origins for failed
// entries exactly as for successful ones (NEWS-09 round-2
// amendment): a flood of failing origins cannot grow the map
// past the cap. The oldest entry is evicted first.
func (e *Extractor) cacheRobotsEntry(origin string, entry robotsCacheEntry) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.robots == nil {
		e.robots = make(map[string]robotsCacheEntry)
	}
	if _, exists := e.robots[origin]; !exists {
		for len(e.robots) >= 256 {
			oldest, oldestAt := "", time.Time{}
			for key, cached := range e.robots {
				if oldest == "" || cached.fetched.Before(oldestAt) {
					oldest, oldestAt = key, cached.fetched
				}
			}
			delete(e.robots, oldest)
		}
	}
	e.robots[origin] = entry
}

func robotsPath(u *url.URL) string {
	p := u.EscapedPath()
	if p == "" {
		p = "/"
	}
	if u.RawQuery != "" {
		p += "?" + u.RawQuery
	}
	return p
}

func parseRobots(body string) robotsRules {
	r := robotsRules{groups: make(map[string][]robotsRule)}
	agents := []string{}
	seenRule := false
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(strings.SplitN(line, "#", 2)[0])
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			continue
		}
		key, value := strings.ToLower(strings.TrimSpace(parts[0])), strings.TrimSpace(parts[1])
		if key == "user-agent" {
			if seenRule {
				agents = nil
				seenRule = false
			}
			agents = append(agents, strings.ToLower(value))
			continue
		}
		if key != "allow" && key != "disallow" {
			continue
		}
		seenRule = true
		for _, agent := range agents {
			r.groups[agent] = append(r.groups[agent], robotsRule{allow: key == "allow", path: value})
		}
	}
	return r
}

func (r robotsRules) Allowed(path, userAgent string) bool {
	userAgent = strings.ToLower(userAgent)
	rules := r.groups["*"]
	bestAgentLength := 0
	for agent, candidateRules := range r.groups {
		if agent != "*" && strings.Contains(userAgent, agent) && len(agent) > bestAgentLength {
			bestAgentLength = len(agent)
			rules = candidateRules
		}
	}
	bestLength, allowed := -1, true
	for _, rule := range rules {
		if rule.path == "" {
			continue
		}
		if robotsPatternMatch(rule.path, path) && len(rule.path) > bestLength {
			bestLength, allowed = len(rule.path), rule.allow
		}
	}
	return allowed
}

func robotsPatternMatch(pattern, path string) bool {
	anchored := strings.HasSuffix(pattern, "$")
	pattern = strings.TrimSuffix(pattern, "$")
	// Classic glob DP over runes; patterns and paths are short.
	p, t := []rune(pattern), []rune(path)
	dp := make([][]bool, len(p)+1)
	for i := range dp {
		dp[i] = make([]bool, len(t)+1)
	}
	dp[0][0] = true
	for i := 1; i <= len(p); i++ {
		if p[i-1] == '*' {
			dp[i][0] = dp[i-1][0]
		}
	}
	for i := 1; i <= len(p); i++ {
		for j := 1; j <= len(t); j++ {
			if p[i-1] == '*' {
				dp[i][j] = dp[i-1][j] || dp[i][j-1]
			} else if p[i-1] == t[j-1] {
				dp[i][j] = dp[i-1][j-1]
			}
		}
	}
	if anchored {
		return dp[len(p)][len(t)]
	}
	for j := 0; j <= len(t); j++ {
		if dp[len(p)][j] {
			return true
		}
	}
	return false
}

type robotsRule struct {
	allow bool
	path  string
}
