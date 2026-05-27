package auth

import "sync"

// devPending: device_code -> user_code, populated by IssueDeviceCode and
// consumed when the binding completes. In-memory only — process restart
// invalidates outstanding flows, which is correct.
var devPending sync.Map

// devBound: device_code -> user_id, set by BindDeviceCode after a browser-
// side login. ExchangeDeviceCode reads-and-clears, returning a JWT for that
// user. The CLI polls ExchangeDeviceCode until the binding shows up.
var devBound sync.Map
