# GoSync Inventory - DEVICE B

This is the DEVICE B synchronization client.

## Run

1. Start the Go server from `1-sync-server`:

```bash
go run .
```

2. Open this component's `index.html` in a browser.
3. Open the other device's `index.html` in another browser tab/window.
4. Make inventory changes.
5. Click **Sync Now**.

The client uses browser `localStorage` to demonstrate offline/local storage and keeps pending changes until synchronization succeeds.
