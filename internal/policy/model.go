package policy

type Metadata struct {
	Name        string   `json:"name"`
	DisplayName string   `json:"displayName"`
	Version     string   `json:"version"`
	Provider    string   `json:"provider"`
	Categories  []string `json:"categories"`
	Description string   `json:"description"`
	IsLatest    bool     `json:"isLatest"`
}

type Pagination struct {
	Offset int `json:"offset"`
	Limit  int `json:"limit"`
	Total  int `json:"total"`
}

type ResponseMeta struct {
	TraceID   string `json:"trace_id"`
	Timestamp string `json:"timestamp"`
	RequestID string `json:"request_id"`
}

type ListResponse struct {
	Count      int          `json:"count"`
	Pagination Pagination   `json:"pagination"`
	Data       []Metadata   `json:"data"`
	Meta       ResponseMeta `json:"meta"`
}

type DataResponse struct {
	Data Metadata `json:"data"`
}
