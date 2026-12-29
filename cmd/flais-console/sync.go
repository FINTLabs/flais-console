package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"strconv"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	"github.com/FINTLabs/flais-console/internal/usersync/entra"
	"github.com/FINTLabs/flais-console/internal/usersync/usersyncer"
	"github.com/jackc/pgx/v5/pgxpool"
)

func loadSync(databaseConfigured bool) (*usersyncer.Worker, error) {
	enabled := false
	var err error
	if raw, set := os.LookupEnv("USERSYNC_ENABLED"); set {
		enabled, err = strconv.ParseBool(raw)
		if err != nil {
			return nil, errors.New("invalid USERSYNC_ENABLED")
		}
	}
	interval := 5 * time.Minute
	if raw, set := os.LookupEnv("USERSYNC_INTERVAL"); set {
		interval, err = time.ParseDuration(raw)
		if err != nil || interval <= 0 {
			return nil, errors.New("invalid USERSYNC_INTERVAL")
		}
	}
	if !enabled {
		return nil, nil
	}
	if !databaseConfigured {
		return nil, errors.New("user sync requires DATABASE_URL")
	}
	tenant, err := entra.UUID(os.Getenv("AZURE_TENANT_ID"))
	if err != nil {
		return nil, errors.New("invalid AZURE_TENANT_ID")
	}
	client, err := entra.UUID(os.Getenv("AZURE_CLIENT_ID"))
	if err != nil {
		return nil, errors.New("invalid AZURE_CLIENT_ID")
	}
	developers, err := entra.UUID(os.Getenv("USERSYNC_DEVELOPERS_GROUP_ID"))
	if err != nil {
		return nil, errors.New("invalid USERSYNC_DEVELOPERS_GROUP_ID")
	}
	admins, err := entra.UUID(os.Getenv("USERSYNC_ADMINISTRATORS_GROUP_ID"))
	if err != nil || developers == admins {
		return nil, errors.New("invalid or duplicate USERSYNC_ADMINISTRATORS_GROUP_ID")
	}
	path := os.Getenv("AZURE_FEDERATED_TOKEN_FILE")
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return nil, errors.New("invalid AZURE_FEDERATED_TOKEN_FILE")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, errors.New("unreadable AZURE_FEDERATED_TOKEN_FILE")
	}
	file.Close()
	credential, err := azidentity.NewWorkloadIdentityCredential(&azidentity.WorkloadIdentityCredentialOptions{
		TenantID: tenant.String(), ClientID: client.String(), TokenFilePath: path,
	})
	if err != nil {
		return nil, errors.New("invalid Azure workload identity configuration")
	}
	return &usersyncer.Worker{Tenant: tenant, Interval: interval, Directory: entra.New(credential, developers, admins)}, nil
}

func startSync(parent context.Context, w usersyncer.Worker, pool *pgxpool.Pool) func() {
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	w.Pool = pool
	w.Log = slog.Default()
	go func() {
		defer close(done)
		w.Run(ctx)
	}()
	return func() { cancel(); <-done }
}
