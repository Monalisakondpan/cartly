package graph

import (
	"context"
	"strings"
	"testing"

	"cartly/backend/graph/model"
)

func TestRegister_RejectsInvalidEmailAddresses(t *testing.T) {
	r := setupTestResolver(t)
	mr := &mutationResolver{r}
	for _, addr := range []string{"victim@x.com\r\nBcc: spam@list.com", "not-an-email", "Name <a@b.co>"} {
		_, err := mr.Register(context.Background(), model.RegisterInput{
			Email: addr, Password: "Strong#Pass1", FirstName: "A", LastName: "B",
			MobileNumber: "9999999999", Country: "IN", Address: "x",
		})
		if err == nil || !strings.Contains(err.Error(), "valid email") {
			t.Errorf("owner %q: want rejection, got %v", addr, err)
		}
		if _, err := mr.RegisterCustomer(context.Background(), customerInput(addr, "Strong#Pass1")); err == nil || !strings.Contains(err.Error(), "valid email") {
			t.Errorf("customer %q: want rejection, got %v", addr, err)
		}
	}
}
