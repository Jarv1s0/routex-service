package coreapi

import (
	"net/http"

	"routex-service/route/httphelper"
)

func coreEvents(w http.ResponseWriter, r *http.Request) {
	events, unsubscribe := ensureCoreManager().SubscribeEvents(16)
	httphelper.ServeWebSocketEvents(w, r, events, unsubscribe)
}
