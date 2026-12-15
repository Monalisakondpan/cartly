package graph

import "testing"

// Customer and seller IDs are numbered separately, so a customer can share a
// seller's numeric ID. myStore must not hand that seller's store to the customer.
func TestMyStore_OnlyForOwners(t *testing.T) {
	f := newOrderFixture(t, "mystoreowner")
	q := &queryResolver{f.r}

	s, err := q.MyStore(contextAsCustomer(f.ownerID))
	if err != nil || s != nil {
		t.Fatalf("customer with the seller's ID got a store: %+v, %v", s, err)
	}
	s, err = q.MyStore(contextAsOwner(f.ownerID))
	if err != nil || s == nil {
		t.Fatalf("owner should get their store: %+v, %v", s, err)
	}
}
