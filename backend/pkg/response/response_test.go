package response

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestSuccessResponse(t *testing.T) {
	r := gin.Default()
	r.GET("/test", func(c *gin.Context) {
		SuccessResponse(c, http.StatusOK, "success", map[string]string{"key": "value"})
		c.Abort()
	})

	req := httptest.NewRequest("GET", "/test", nil)
	resp := httptest.NewRecorder()
	r.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("Expected status %d, got %d", http.StatusOK, resp.Code)
	}

	var result map[string]interface{}
	if err := json.Unmarshal(resp.Body.Bytes(), &result); err != nil {
		t.Fatalf("Failed to parse JSON: %v", err)
	}

	if msg, ok := result["message"].(string); !ok || msg != "success" {
		t.Errorf("Expected message 'success', got %v", result["message"])
	}
	if data, ok := result["data"].(map[string]interface{}); ok {
		if k, ok2 := data["key"].(string); !ok2 || k != "value" {
			t.Errorf("Expected data key='value'=%v, got %v", k, data)
		}
	}
}

func TestError(t *testing.T) {
	r := gin.Default()
	r.GET("/error", func(c *gin.Context) {
		Error(c, http.StatusInternalServerError, "server error")
		c.Abort()
	})

	req := httptest.NewRequest("GET", "/error", nil)
	resp := httptest.NewRecorder()
	r.ServeHTTP(resp, req)

	if resp.Code != http.StatusInternalServerError {
		t.Errorf("Expected status %d, got %d", http.StatusInternalServerError, resp.Code)
	}

	var result map[string]interface{}
	if err := json.Unmarshal(resp.Body.Bytes(), &result); err != nil {
		t.Fatalf("Failed to parse JSON: %v", err)
	}
	if msg, ok := result["message"].(string); !ok || msg != "server error" {
		t.Errorf("Expected message 'server error', got %v", result["message"])
	}
	if result["data"] != nil {
		t.Errorf("Expected data to be null, got %v", result["data"])
	}
}

func TestBadRequest(t *testing.T) {
	r := gin.Default()
	r.GET("/bad", func(c *gin.Context) {
		BadRequest(c, "invalid input")
		c.Abort()
	})

	req := httptest.NewRequest("GET", "/bad", nil)
	resp := httptest.NewRecorder()
	r.ServeHTTP(resp, req)

	if resp.Code != http.StatusBadRequest {
		t.Errorf("Expected status %d, got %d", http.StatusBadRequest, resp.Code)
	}
}

func TestUnauthorized(t *testing.T) {
	r := gin.Default()
	r.GET("/unauth", func(c *gin.Context) {
		Unauthorized(c)
		c.Abort()
	})

	req := httptest.NewRequest("GET", "/unauth", nil)
	resp := httptest.NewRecorder()
	r.ServeHTTP(resp, req)

	if resp.Code != http.StatusUnauthorized {
		t.Errorf("Expected status %d, got %d", http.StatusUnauthorized, resp.Code)
	}
}

func TestSuccess(t *testing.T) {
	r := gin.Default()
	r.GET("/success", func(c *gin.Context) {
		Success(c, map[string]string{"key": "value"})
		c.Abort()
	})

	req := httptest.NewRequest("GET", "/success", nil)
	resp := httptest.NewRecorder()
	r.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("Expected status %d, got %d", http.StatusOK, resp.Code)
	}

	var result map[string]interface{}
	if err := json.Unmarshal(resp.Body.Bytes(), &result); err != nil {
		t.Fatalf("Failed to parse JSON: %v", err)
	}
	if code, ok := result["code"].(float64); !ok || code != 0 {
		t.Errorf("Expected code 0, got %v", result["code"])
	}
	if msg, ok := result["message"].(string); !ok || msg != "success" {
		t.Errorf("Expected message 'success', got %v", result["message"])
	}
}

func TestCreated(t *testing.T) {
	r := gin.Default()
	r.GET("/created", func(c *gin.Context) {
		Created(c, map[string]string{"id": "123"})
		c.Abort()
	})

	req := httptest.NewRequest("GET", "/created", nil)
	resp := httptest.NewRecorder()
	r.ServeHTTP(resp, req)

	if resp.Code != http.StatusCreated {
		t.Fatalf("Expected status %d, got %d", http.StatusCreated, resp.Code)
	}

	var result map[string]interface{}
	if err := json.Unmarshal(resp.Body.Bytes(), &result); err != nil {
		t.Fatalf("Failed to parse JSON: %v", err)
	}
	if code, ok := result["code"].(float64); !ok || code != 0 {
		t.Errorf("Expected code 0, got %v", result["code"])
	}
	if msg, ok := result["message"].(string); !ok || msg != "created" {
		t.Errorf("Expected message 'created', got %v", result["message"])
	}
}

func TestInternalError(t *testing.T) {
	r := gin.Default()
	r.GET("/internal", func(c *gin.Context) {
		InternalError(c, "something went wrong")
		c.Abort()
	})

	req := httptest.NewRequest("GET", "/internal", nil)
	resp := httptest.NewRecorder()
	r.ServeHTTP(resp, req)

	if resp.Code != http.StatusInternalServerError {
		t.Fatalf("Expected status %d, got %d", http.StatusInternalServerError, resp.Code)
	}

	var result map[string]interface{}
	if err := json.Unmarshal(resp.Body.Bytes(), &result); err != nil {
		t.Fatalf("Failed to parse JSON: %v", err)
	}
	if code, ok := result["code"].(float64); !ok || code != 5001 {
		t.Errorf("Expected code 5001, got %v", result["code"])
	}
	if msg, ok := result["message"].(string); !ok || msg != "something went wrong" {
		t.Errorf("Expected message 'something went wrong', got %v", result["message"])
	}
	if result["data"] != nil {
		t.Errorf("Expected data to be null, got %v", result["data"])
	}
}

func TestNotFound(t *testing.T) {
	r := gin.Default()
	r.GET("/notfound", func(c *gin.Context) {
		NotFound(c, "resource not found")
		c.Abort()
	})

	req := httptest.NewRequest("GET", "/notfound", nil)
	resp := httptest.NewRecorder()
	r.ServeHTTP(resp, req)

	if resp.Code != http.StatusNotFound {
		t.Fatalf("Expected status %d, got %d", http.StatusNotFound, resp.Code)
	}

	var result map[string]interface{}
	if err := json.Unmarshal(resp.Body.Bytes(), &result); err != nil {
		t.Fatalf("Failed to parse JSON: %v", err)
	}
	if msg, ok := result["message"].(string); !ok || msg != "resource not found" {
		t.Errorf("Expected message 'resource not found', got %v", result["message"])
	}
}

func TestUnauthorizedWithCustomMessage(t *testing.T) {
	r := gin.Default()
	r.GET("/unauth-custom", func(c *gin.Context) {
		Unauthorized(c, "insufficient permissions")
		c.Abort()
	})

	req := httptest.NewRequest("GET", "/unauth-custom", nil)
	resp := httptest.NewRecorder()
	r.ServeHTTP(resp, req)

	if resp.Code != http.StatusUnauthorized {
		t.Fatalf("Expected status %d, got %d", http.StatusUnauthorized, resp.Code)
	}

	var result map[string]interface{}
	if err := json.Unmarshal(resp.Body.Bytes(), &result); err != nil {
		t.Fatalf("Failed to parse JSON: %v", err)
	}
	if msg, ok := result["message"].(string); !ok || msg != "insufficient permissions" {
		t.Errorf("Expected message 'insufficient permissions', got %v", result["message"])
	}
}

func TestPaginated(t *testing.T) {
	r := gin.Default()
	items := []string{"item1", "item2", "item3"}
	r.GET("/paginated64", func(c *gin.Context) {
		Paginated(c, items, 150, 1, 10)
		c.Abort()
	})

	req := httptest.NewRequest("GET", "/paginated64", nil)
	resp := httptest.NewRecorder()
	r.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("Expected status %d, got %d", http.StatusOK, resp.Code)
	}

	var result map[string]interface{}
	if err := json.Unmarshal(resp.Body.Bytes(), &result); err != nil {
		t.Fatalf("Failed to parse JSON: %v", err)
	}
	if data, ok := result["data"].(map[string]interface{}); ok {
		pag, ok2 := data["pagination"].(map[string]interface{})
		if !ok2 {
			t.Fatal("Pagination not found in data")
		}
		if pag["page"].(float64) != 1 || pag["page_size"].(float64) != 10 || pag["total"].(float64) != 150 {
			t.Errorf("Unexpected pagination values: %+v", pag)
		}
		if pag["total_pages"].(float64) != 15 {
			t.Errorf("Expected total_pages 15, got %v", pag["total_pages"])
		}
	}
}

func TestPaginatedResponse(t *testing.T) {
	r := gin.Default()
	items := []interface{}{"item1", "item2", "item3"}
	r.GET("/paginated", func(c *gin.Context) {
		PaginatedResponse(c, items, 100, 1, 10)
		c.Abort()
	})

	req := httptest.NewRequest("GET", "/paginated", nil)
	resp := httptest.NewRecorder()
	r.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Errorf("Expected status %d, got %d", http.StatusOK, resp.Code)
	}

	var result map[string]interface{}
	if err := json.Unmarshal(resp.Body.Bytes(), &result); err != nil {
		t.Fatalf("Failed to parse JSON: %v", err)
	}
	if data, ok := result["data"].(map[string]interface{}); ok {
		pag, ok2 := data["pagination"].(map[string]interface{})
		if !ok2 {
			t.Fatal("Pagination not found in data")
		}
		if pag["page"].(float64) != 1 || pag["page_size"].(float64) != 10 || pag["total"].(float64) != 100 {
			t.Errorf("Unexpected pagination values: %+v", pag)
		}
	}
}
