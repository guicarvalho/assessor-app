package portfolio

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"net/http"
	"strings"
	"sync"
	"time"

	"assessor/internal/exchange"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type query struct {
	Date string `json:"date,omitempty"`
}
type positionQuery struct {
	Date   string `json:"date,omitempty"`
	Limit  int    `json:"limit,omitempty"`
	Cursor string `json:"cursor,omitempty"`
}
type assetQuery struct {
	Date    string `json:"date,omitempty"`
	AssetID string `json:"asset_id"`
}
type page struct {
	Items      []Position `json:"items"`
	NextCursor *string    `json:"next_cursor"`
}
type envelope struct {
	Status   string          `json:"status"`
	DataBase *string         `json:"data_base"`
	Mode     string          `json:"mode"`
	Rates    []exchange.Rate `json:"rates"`
	Warnings []Warning       `json:"warnings"`
	Data     any             `json:"data"`
}

func wrap(r Result, d any) envelope {
	return envelope{r.Status, r.DataBase, r.Mode, r.Rates, r.Warnings, d}
}
func MCPHandler(db *sql.DB) http.Handler { return MCPHandlerWithClient(db, exchange.Client{}) }

func MCPHandlerWithClient(db *sql.DB, client exchange.Client) http.Handler {
	server := mcp.NewServer(&mcp.Implementation{Name: "assessor", Version: "0.3.0"}, nil)
	addTool(server, &mcp.Tool{Name: "portfolio_summary", Description: "Resumo da carteira"}, func(ctx context.Context, _ *mcp.CallToolRequest, in query) (*mcp.CallToolResult, any, error) {
		if in.Date != "" {
			if _, err := time.Parse("2006-01-02", in.Date); err != nil {
				return nil, nil, fmt.Errorf("data inválida")
			}
		}
		r, e := Read(ctx, db, in.Date, client)
		return nil, r, e
	})
	addTool(server, &mcp.Tool{Name: "portfolio_asset", Description: "Detalhe de um ativo"}, func(ctx context.Context, _ *mcp.CallToolRequest, in assetQuery) (*mcp.CallToolResult, any, error) {
		if in.Date != "" {
			if _, err := time.Parse("2006-01-02", in.Date); err != nil {
				return nil, nil, fmt.Errorf("data inválida")
			}
		}
		if in.AssetID == "" {
			return nil, nil, fmt.Errorf("asset_id inválido")
		}
		r, e := Read(ctx, db, in.Date, client)
		if e != nil {
			return nil, nil, e
		}
		if r.Data != nil {
			for _, p := range r.Data.Positions {
				if p.AssetID == in.AssetID {
					return nil, wrap(r, p), nil
				}
			}
		}
		r.Status = "not_found"
		return nil, wrap(r, nil), nil
	})
	type state struct {
		result  Result
		offset  int
		version int64
	}
	var mu sync.Mutex
	pages := map[string]state{}
	addTool(server, &mcp.Tool{Name: "portfolio_positions", Description: "Posições paginadas"}, func(ctx context.Context, _ *mcp.CallToolRequest, in positionQuery) (*mcp.CallToolResult, any, error) {
		if in.Date != "" {
			if _, err := time.Parse("2006-01-02", in.Date); err != nil {
				return nil, nil, fmt.Errorf("data inválida")
			}
		}
		if in.Limit == 0 {
			in.Limit = 50
		}
		if in.Limit < 1 || in.Limit > 100 {
			return nil, nil, fmt.Errorf("limite inválido")
		}
		var s state
		if in.Cursor != "" {
			mu.Lock()
			var ok bool
			s, ok = pages[in.Cursor]
			delete(pages, in.Cursor)
			mu.Unlock()
			if !ok {
				return nil, nil, fmt.Errorf("cursor inválido")
			}
			if in.Date != "" && (s.result.DataBase == nil || *s.result.DataBase != in.Date || s.result.Mode != "historical") {
				return nil, nil, fmt.Errorf("cursor inválido")
			}
			var version int64
			if s.result.DataBase == nil || db.QueryRowContext(ctx, `SELECT version FROM portfolio_snapshots WHERE data_base=$1`, *s.result.DataBase).Scan(&version) != nil || version != s.version {
				return nil, nil, fmt.Errorf("cursor inválido")
			}
		} else {
			if in.Date != "" {
				if _, err := time.Parse("2006-01-02", in.Date); err != nil {
					return nil, nil, fmt.Errorf("data inválida")
				}
			}
			r, e := Read(ctx, db, in.Date, client)
			if e != nil {
				return nil, nil, e
			}
			s.result = r
			s.version = r.Version
		}
		if s.result.Data == nil {
			return nil, wrap(s.result, nil), nil
		}
		end := s.offset + in.Limit
		if end > len(s.result.Data.Positions) {
			end = len(s.result.Data.Positions)
		}
		p := page{Items: s.result.Data.Positions[s.offset:end]}
		if end < len(s.result.Data.Positions) {
			b := make([]byte, 16)
			if _, e := rand.Read(b); e != nil {
				return nil, nil, e
			}
			token := hex.EncodeToString(b)
			p.NextCursor = &token
			mu.Lock()
			pages[token] = state{s.result, end, s.version}
			mu.Unlock()
		}
		return nil, wrap(s.result, p), nil
	})
	return mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, nil)
}

// addTool preserva erros JSON-RPC no contrato de chamadas MCP.
func addTool[T any](server *mcp.Server, tool *mcp.Tool, handler func(context.Context, *mcp.CallToolRequest, T) (*mcp.CallToolResult, any, error)) {
	switch tool.Name {
	case "portfolio_summary":
		tool.InputSchema = json.RawMessage(`{"type":"object","properties":{"date":{"type":"string","description":"Data-base AAAA-MM-DD; ausente usa visão atual"}},"additionalProperties":false}`)
	case "portfolio_positions":
		tool.InputSchema = json.RawMessage(`{"type":"object","properties":{"date":{"type":"string"},"limit":{"type":"integer","minimum":1,"maximum":100},"cursor":{"type":"string"}},"additionalProperties":false}`)
	case "portfolio_asset":
		tool.InputSchema = json.RawMessage(`{"type":"object","properties":{"date":{"type":"string"},"asset_id":{"type":"string"}},"required":["asset_id"],"additionalProperties":false}`)
	}
	server.AddTool(tool, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var input T
		if err := json.Unmarshal(req.Params.Arguments, &input); err != nil {
			return nil, &jsonrpc.Error{Code: -32602, Message: "argumentos inválidos"}
		}
		result, output, err := handler(ctx, req, input)
		if err != nil {
			code := int64(-32603)
			if strings.Contains(err.Error(), "inválid") {
				code = -32602
			}
			return nil, &jsonrpc.Error{Code: code, Message: err.Error()}
		}
		if result == nil {
			result = &mcp.CallToolResult{}
		}
		result.StructuredContent = output
		return result, nil
	})
}
