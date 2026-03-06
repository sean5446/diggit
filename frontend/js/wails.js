// Wails JS Runtime
// This file provides the runtime API for Wails v2 applications

window.wails = {
    runtime: {
        EventsOn: function(eventName, callback) {
            if (window.go && window.go.runtime && window.go.runtime.EventsOn) {
                window.go.runtime.EventsOn(eventName, callback);
            } else {
                // Fallback for development - poll for callback
                setInterval(function() {
                    if (window.go && window.go.runtime && window.go.runtime.EventsOn) {
                        window.go.runtime.EventsOn(eventName, callback);
                    }
                }, 100);
            }
        },
        EventsEmit: function(eventName, data) {
            if (window.go && window.go.runtime && window.go.runtime.EventsEmit) {
                window.go.runtime.EventsEmit(eventName, data);
            }
        }
    }
};

// Auto-initialize when DOM is ready
document.addEventListener('DOMContentLoaded', function() {
    // Wait for window.go to be available
    function initWails() {
        if (window.go) {
            console.log('Wails runtime initialized');
        } else {
            setTimeout(initWails, 100);
        }
    }
    initWails();
});
