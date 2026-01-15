package jira

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Client represents a Jira API client
type Client struct {
	config      *Config
	httpClient  *http.Client
	rateLimiter *time.Ticker
}

// NewClient creates a new Jira client
func NewClient(config *Config) *Client {
	return &Client{
		config: config,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
		// Conservative rate limiting: 1 request per 100ms = 10 req/sec
		rateLimiter: time.NewTicker(100 * time.Millisecond),
	}
}

// doRequest performs an HTTP request with auth and rate limiting
func (c *Client) doRequest(method, path string, body io.Reader) (*http.Response, error) {
	// Wait for rate limiter
	<-c.rateLimiter.C

	fullURL := c.config.URL + path
	req, err := http.NewRequest(method, fullURL, body)
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}

	// Basic auth
	req.SetBasicAuth(c.config.User, c.config.APIToken)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("executing request: %w", err)
	}

	// Handle rate limiting
	if resp.StatusCode == http.StatusTooManyRequests {
		resp.Body.Close()
		// Exponential backoff
		time.Sleep(2 * time.Second)
		return c.doRequest(method, path, body)
	}

	if resp.StatusCode >= 400 {
		bodyBytes, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return nil, fmt.Errorf("API error %d: %s", resp.StatusCode, string(bodyBytes))
	}

	return resp, nil
}

// Search performs a JQL search
func (c *Client) Search(jql string, startAt int, maxResults int) (*SearchResponse, error) {
	if maxResults == 0 {
		maxResults = 50 // Default page size
	}

	params := url.Values{}
	params.Set("jql", jql)
	params.Set("startAt", strconv.Itoa(startAt))
	params.Set("maxResults", strconv.Itoa(maxResults))
	params.Set("fields", "summary,description,status,assignee,reporter,priority,issuetype,created,updated,duedate,issuelinks,subtasks,parent,attachment")

	path := "/rest/api/3/search/jql?" + params.Encode()
	resp, err := c.doRequest("GET", path, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var result SearchResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decoding response: %w", err)
	}

	return &result, nil
}

// SearchAllLight fetches all issues with minimal fields (key + summary only) for fast listing
func (c *Client) SearchAllLight(jql string) ([]Issue, error) {
	var allIssues []Issue
	startAt := 0
	maxResults := 100 // Larger page size for efficiency

	for {
		params := url.Values{}
		params.Set("jql", jql)
		params.Set("startAt", strconv.Itoa(startAt))
		params.Set("maxResults", strconv.Itoa(maxResults))
		// Include fields needed for .info file (no expansions for performance)
		params.Set("fields", "key,summary,description,status,assignee,reporter,priority,issuetype,created,updated,issuelinks,parent")

		path := "/rest/api/3/search/jql?" + params.Encode()
		resp, err := c.doRequest("GET", path, nil)
		if err != nil {
			return nil, err
		}

		var result SearchResponse
		if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
			resp.Body.Close()
			return nil, fmt.Errorf("decoding response: %w", err)
		}
		resp.Body.Close()

		allIssues = append(allIssues, result.Issues...)

		// Check if we've fetched all issues
		if startAt+len(result.Issues) >= result.Total {
			break
		}

		startAt += len(result.Issues)
	}

	return allIssues, nil
}

// SearchJSON performs a JQL search and returns raw JSON (fetches all pages)
func (c *Client) SearchJSON(jql string) (string, error) {
	var allIssues []Issue
	startAt := 0
	maxResults := 50

	for {
		params := url.Values{}
		params.Set("jql", jql)
		params.Set("startAt", strconv.Itoa(startAt))
		params.Set("maxResults", strconv.Itoa(maxResults))
		params.Set("fields", "summary,description,status,assignee,reporter,priority,issuetype,created,updated,duedate")

		path := "/rest/api/3/search/jql?" + params.Encode()
		resp, err := c.doRequest("GET", path, nil)
		if err != nil {
			return "", err
		}

		var result SearchResponse
		if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
			resp.Body.Close()
			return "", fmt.Errorf("decoding response: %w", err)
		}
		resp.Body.Close()

		allIssues = append(allIssues, result.Issues...)

		// Check if we've fetched all issues
		if startAt+len(result.Issues) >= result.Total {
			break
		}

		startAt += len(result.Issues)
	}

	// Marshal all issues into JSON
	combinedResult := SearchResponse{
		Issues:     allIssues,
		StartAt:    0,
		MaxResults: len(allIssues),
		Total:      len(allIssues),
	}

	body, err := json.Marshal(combinedResult)
	if err != nil {
		return "", fmt.Errorf("marshaling response: %w", err)
	}

	return string(body), nil
}

// GetIssue retrieves a single issue by key
func (c *Client) GetIssue(key string) (*Issue, error) {
	params := url.Values{}
	params.Set("fields", "summary,description,status,assignee,reporter,priority,issuetype,created,updated,duedate,issuelinks,subtasks,parent,attachment")

	path := "/rest/api/3/issue/" + key + "?" + params.Encode()
	resp, err := c.doRequest("GET", path, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var issue Issue
	if err := json.NewDecoder(resp.Body).Decode(&issue); err != nil {
		return nil, fmt.Errorf("decoding response: %w", err)
	}

	return &issue, nil
}

// GetComments retrieves comments for an issue
func (c *Client) GetComments(key string, startAt int, maxResults int) (*CommentsResponse, error) {
	if maxResults == 0 {
		maxResults = 50
	}

	params := url.Values{}
	params.Set("startAt", strconv.Itoa(startAt))
	params.Set("maxResults", strconv.Itoa(maxResults))

	path := "/rest/api/3/issue/" + key + "/comment?" + params.Encode()
	resp, err := c.doRequest("GET", path, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var result CommentsResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decoding response: %w", err)
	}

	return &result, nil
}

// GetTransitions retrieves available transitions for an issue
func (c *Client) GetTransitions(key string) (*TransitionsResponse, error) {
	path := "/rest/api/3/issue/" + key + "/transitions"
	resp, err := c.doRequest("GET", path, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var result TransitionsResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decoding response: %w", err)
	}

	return &result, nil
}

// GetChangelog retrieves the changelog (history) for an issue
func (c *Client) GetChangelog(key string, startAt int, maxResults int) (*ChangelogResponse, error) {
	if maxResults == 0 {
		maxResults = 100
	}

	params := url.Values{}
	params.Set("startAt", strconv.Itoa(startAt))
	params.Set("maxResults", strconv.Itoa(maxResults))

	path := "/rest/api/3/issue/" + key + "/changelog?" + params.Encode()
	resp, err := c.doRequest("GET", path, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var result ChangelogResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decoding response: %w", err)
	}

	return &result, nil
}

// GetAttachment downloads an attachment by ID
func (c *Client) GetAttachment(contentURL string) ([]byte, error) {
	// Wait for rate limiter
	<-c.rateLimiter.C

	req, err := http.NewRequest("GET", contentURL, nil)
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}

	req.SetBasicAuth(c.config.User, c.config.APIToken)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("executing request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API error %d", resp.StatusCode)
	}

	return io.ReadAll(resp.Body)
}

// SearchAllPages performs a JQL search and fetches all pages
func (c *Client) SearchAllPages(jql string, pageSize int) ([]Issue, error) {
	if pageSize == 0 {
		pageSize = 50
	}

	var allIssues []Issue
	startAt := 0

	for {
		result, err := c.Search(jql, startAt, pageSize)
		if err != nil {
			return nil, err
		}

		allIssues = append(allIssues, result.Issues...)

		// Check if we've fetched all results
		if startAt+len(result.Issues) >= result.Total {
			break
		}

		startAt += len(result.Issues)
	}

	return allIssues, nil
}

// ValidateJQL validates a JQL query
func (c *Client) ValidateJQL(jql string) error {
	body := strings.NewReader(fmt.Sprintf(`{"queries": ["%s"]}`, jql))
	path := "/rest/api/3/jql/parse"

	resp, err := c.doRequest("POST", path, body)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	// Check if there are errors in the response
	var result struct {
		Queries []struct {
			Errors []string `json:"errors"`
		} `json:"queries"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return fmt.Errorf("decoding response: %w", err)
	}

	if len(result.Queries) > 0 && len(result.Queries[0].Errors) > 0 {
		return fmt.Errorf("invalid JQL: %s", strings.Join(result.Queries[0].Errors, ", "))
	}

	return nil
}

// GetURL returns the Jira base URL
func (c *Client) GetURL() string {
	if c.config == nil {
		return ""
	}
	return c.config.URL
}
