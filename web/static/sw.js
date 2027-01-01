// A service worker that does nothing, on purpose. Without one, Chrome on Android
// opens the cookbook first when someone shares a link to Dogear, and waits five
// seconds for a service worker before it sends the link. It need not handle any
// requests for that, and so it can't slow down or break any.
"use strict";
