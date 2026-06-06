// Wails runtime stub

export function EventsOn(eventName, ...callbacks) {
  return window['runtime']['EventsOn'](eventName, ...callbacks);
}

export function EventsOff(eventName) {
  return window['runtime']['EventsOff'](eventName);
}

export function EventsEmit(eventName, ...data) {
  return window['runtime']['EventsEmit'](eventName, ...data);
}

export function WindowSetTitle(title) {
  return window['runtime']['WindowSetTitle'](title);
}
