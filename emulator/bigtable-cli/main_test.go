package main

import (
	"testing"
	"time"

	"cloud.google.com/go/bigtable/admin/apiv2/adminpb"
	"cloud.google.com/go/bigtable/bttest"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestTableCommandsUseEmulator(t *testing.T) {
	server, err := bttest.NewServer("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	t.Setenv("BIGTABLE_EMULATOR_HOST", server.Addr)
	t.Setenv("BIGTABLE_PROJECT", "local-project")
	t.Setenv("BIGTABLE_INSTANCE", "local-instance")
	ctx := t.Context()
	cli, err := connect(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer cli.close()

	for _, family := range []string{"cf1", "other", "other"} {
		handleCreate(ctx, cli, []string{"create", "demo", family}, time.Now())
	}
	req := &adminpb.GetTableRequest{Name: "projects/local-project/instances/local-instance/tables/demo", View: adminpb.Table_SCHEMA_VIEW}
	table, err := cli.admin.GetTable(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if table.ColumnFamilies["cf1"] == nil || table.ColumnFamilies["other"] == nil {
		t.Fatalf("missing column families: %v", table.ColumnFamilies)
	}
	names, err := cli.tableNames(ctx)
	if err != nil || len(names) != 1 || names[0] != "demo" {
		t.Fatalf("list tables: got %v, %v", names, err)
	}
	handleDelete(ctx, cli, []string{"delete", "demo"}, time.Now())
	if _, err = cli.admin.GetTable(ctx, req); status.Code(err) != codes.NotFound {
		t.Fatalf("want table not found after delete, got %v", err)
	}
}
