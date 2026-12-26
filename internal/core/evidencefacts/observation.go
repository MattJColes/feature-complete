package evidencefacts

// Exchange is the JSON an exchange item holds.
type Exchange struct {
	Request  ExchangeRequest  `json:"request"`
	Response ExchangeResponse `json:"response"`
}

// ExchangeRequest is the recorded HTTP request.
type ExchangeRequest struct {
	Method  string            `json:"method"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers,omitempty"`
	Body    string            `json:"body,omitempty"`
}

// ExchangeResponse is the recorded HTTP response.
type ExchangeResponse struct {
	Status        int               `json:"status"`
	Headers       map[string]string `json:"headers,omitempty"`
	Body          string            `json:"body"`
	BodyTruncated bool              `json:"body_truncated,omitempty"`
}

// Observation is one inspected browser property.
type Observation struct {
	Role     string  `json:"role,omitempty"`
	Name     string  `json:"name,omitempty"`
	Property string  `json:"property"`
	Value    *string `json:"value"`
}

// PageURLPrefix separates a snapshot's URL from the accessibility tree.
const PageURLPrefix = "Page URL: "
