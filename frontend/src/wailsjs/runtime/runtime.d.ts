// Wails runtime type declarations

export function EventsOn(eventName: string, ...callbacks: ((...args: any[]) => void)[]): void;
export function EventsOff(eventName: string): void;
export function EventsEmit(eventName: string, ...data: any[]): void;
export function WindowSetTitle(title: string): void;
