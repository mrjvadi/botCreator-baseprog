package config

import "testing"

func TestMongoDatabaseName(t *testing.T) {
	if got := MongoDatabaseName("mongodb://127.0.0.1:27017/currency_dev"); got != "currency_dev" {
		t.Fatalf("MongoDatabaseName() = %q, want currency_dev", got)
	}
	if got := MongoDatabaseName("mongodb://127.0.0.1:27017"); got != "baseprog" {
		t.Fatalf("MongoDatabaseName() without a path = %q, want baseprog", got)
	}
	if got := MongoDatabaseName("not a mongo url"); got != "baseprog" {
		t.Fatalf("MongoDatabaseName() with an invalid URI = %q, want baseprog", got)
	}
}
