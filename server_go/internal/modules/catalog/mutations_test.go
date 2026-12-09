package catalog

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"

	"terax_server/internal/core/contract"
	"terax_server/internal/core/host"
)

func TestCatalogDeletePublishesCommittedIdentityAndInvalidates(t *testing.T) {
	for _, kind := range []string{"product", "variant"} {
		t.Run(kind, func(t *testing.T) {
			svc, mock, cleanup := newMockCatalogService(t)
			defer cleanup()
			m := New()
			m.svc = svc
			var got []contract.HardwareCatalogUpdatedEvent
			host.Subscribe(svc.events, func(_ context.Context, e contract.HardwareCatalogUpdatedEvent) {
				got = append(got, e)
				m.invalidateReadCache()
			})
			gen := m.cacheGen.Load()
			m.cacheSet("stats", gin.H{"totalItems": 2}, time.Minute, gen)
			if kind == "variant" {
				mock.ExpectQuery("SELECT `product_id` FROM `terax_variant`").WillReturnRows(sqlmock.NewRows([]string{"product_id"}).AddRow(1))
			}
			mock.ExpectBegin()
			wantSlugs := []string{"base", "variant"}
			if kind == "product" {
				mock.ExpectQuery("SELECT .* FROM `terax_product`.*FOR UPDATE").WillReturnRows(sqlmock.NewRows([]string{"id", "slug", "category"}).AddRow(1, "base", "desktop_gpu"))
				mock.ExpectQuery("SELECT `slug` FROM `terax_variant`.*FOR UPDATE").WithArgs(uint64(1)).WillReturnRows(sqlmock.NewRows([]string{"slug"}).AddRow("variant"))
				mock.ExpectExec("DELETE FROM `terax_product`").WithArgs(uint64(1)).WillReturnResult(sqlmock.NewResult(0, 1))
			} else {
				wantSlugs = []string{"variant"}
				mock.ExpectQuery("SELECT `category` FROM `terax_product`.*FOR SHARE").WillReturnRows(sqlmock.NewRows([]string{"category"}).AddRow("desktop_gpu"))
				mock.ExpectQuery("SELECT .* FROM `terax_variant`.*FOR UPDATE").WillReturnRows(sqlmock.NewRows([]string{"id", "slug", "product_id"}).AddRow(2, "variant", 1))
				mock.ExpectExec("DELETE FROM `terax_variant`").WithArgs(uint64(2)).WillReturnResult(sqlmock.NewResult(0, 1))
			}
			mock.ExpectCommit()
			var err error
			if kind == "product" {
				err = svc.DeleteProduct(context.Background(), 1)
			} else {
				err = svc.DeleteVariant(context.Background(), 2)
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 1 || got[0].Category != "desktop_gpu" || !reflect.DeepEqual(got[0].Slugs, wantSlugs) || got[0].UpdatedAt.IsZero() {
				t.Fatalf("incomplete delete event: %+v", got)
			}
			if _, ok := m.cacheGet("stats"); ok {
				t.Fatal("deleted catalog remains cached")
			}
			m.cacheSet("stats", gin.H{"totalItems": 2}, time.Minute, gen)
			if _, ok := m.cacheGet("stats"); ok {
				t.Fatal("in-flight pre-delete response repopulated cache")
			}
		})
	}
}

func TestCatalogFailedOrMissingDeleteDoesNotPublish(t *testing.T) {
	for _, mode := range []string{"missing", "query_error", "delete_error", "commit_error"} {
		t.Run(mode, func(t *testing.T) {
			svc, mock, cleanup := newMockCatalogService(t)
			defer cleanup()
			events := 0
			host.Subscribe(svc.events, func(_ context.Context, _ contract.HardwareCatalogUpdatedEvent) { events++ })
			mock.ExpectBegin()
			q := mock.ExpectQuery("SELECT .* FROM `terax_product`.*FOR UPDATE")
			switch mode {
			case "missing":
				q.WillReturnRows(sqlmock.NewRows([]string{"id", "slug", "category"}))
				mock.ExpectCommit()
			case "query_error":
				q.WillReturnError(errors.New("read failed"))
				mock.ExpectRollback()
			default:
				q.WillReturnRows(sqlmock.NewRows([]string{"id", "slug", "category"}).AddRow(1, "base", "desktop_gpu"))
				mock.ExpectQuery("SELECT `slug` FROM `terax_variant`.*FOR UPDATE").WillReturnRows(sqlmock.NewRows([]string{"slug"}))
				d := mock.ExpectExec("DELETE FROM `terax_product`")
				if mode == "delete_error" {
					d.WillReturnError(errors.New("delete failed"))
					mock.ExpectRollback()
				} else {
					d.WillReturnResult(sqlmock.NewResult(0, 1))
					mock.ExpectCommit().WillReturnError(errors.New("commit failed"))
				}
			}
			err := svc.DeleteProduct(context.Background(), 1)
			if mode == "missing" && err != nil {
				t.Fatal(err)
			}
			if mode != "missing" && err == nil {
				t.Fatal("expected failure")
			}
			if events != 0 {
				t.Fatal("uncommitted or missing delete published event")
			}
		})
	}
}

func TestDeleteVariantRechecksConcurrentParentChange(t *testing.T) {
	svc, mock, cleanup := newMockCatalogService(t)
	defer cleanup()
	var events []contract.HardwareCatalogUpdatedEvent
	host.Subscribe(svc.events, func(_ context.Context, e contract.HardwareCatalogUpdatedEvent) { events = append(events, e) })
	mock.ExpectQuery("SELECT `product_id` FROM `terax_variant`").WillReturnRows(sqlmock.NewRows([]string{"product_id"}).AddRow(1))
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT `category` FROM `terax_product`.*FOR SHARE").WillReturnRows(sqlmock.NewRows([]string{"category"}).AddRow("server_cpu"))
	mock.ExpectQuery("SELECT .* FROM `terax_variant`.*FOR UPDATE").WillReturnRows(sqlmock.NewRows([]string{"id", "slug", "product_id"}).AddRow(9, "renamed", 2))
	mock.ExpectRollback()
	mock.ExpectQuery("SELECT `product_id` FROM `terax_variant`").WillReturnRows(sqlmock.NewRows([]string{"product_id"}).AddRow(2))
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT `category` FROM `terax_product`.*FOR SHARE").WillReturnRows(sqlmock.NewRows([]string{"category"}).AddRow("desktop_gpu"))
	mock.ExpectQuery("SELECT .* FROM `terax_variant`.*FOR UPDATE").WillReturnRows(sqlmock.NewRows([]string{"id", "slug", "product_id"}).AddRow(9, "renamed", 2))
	mock.ExpectExec("DELETE FROM `terax_variant`").WithArgs(uint64(9)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	if err := svc.DeleteVariant(context.Background(), 9); err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].Category != "desktop_gpu" || !reflect.DeepEqual(events[0].Slugs, []string{"renamed"}) {
		t.Fatalf("wrong identity from earlier parent: %+v", events)
	}
}

func TestDeleteVariantParentChangeRetryIsBounded(t *testing.T) {
	svc, mock, cleanup := newMockCatalogService(t)
	defer cleanup()
	events := 0
	host.Subscribe(svc.events, func(_ context.Context, _ contract.HardwareCatalogUpdatedEvent) { events++ })
	for i := 0; i < 3; i++ {
		mock.ExpectQuery("SELECT `product_id` FROM `terax_variant`").WillReturnRows(sqlmock.NewRows([]string{"product_id"}).AddRow(1))
		mock.ExpectBegin()
		mock.ExpectQuery("SELECT `category` FROM `terax_product`.*FOR SHARE").WillReturnRows(sqlmock.NewRows([]string{"category"}).AddRow("server_cpu"))
		mock.ExpectQuery("SELECT .* FROM `terax_variant`.*FOR UPDATE").WillReturnRows(sqlmock.NewRows([]string{"id", "slug", "product_id"}).AddRow(9, "moving", 2))
		mock.ExpectRollback()
	}
	if err := svc.DeleteVariant(context.Background(), 9); !errors.Is(err, errVariantParentChanged) {
		t.Fatalf("expected bounded retry error, got %v", err)
	}
	if events != 0 {
		t.Fatal("uncommitted deletion published event")
	}
}
