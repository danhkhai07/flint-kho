/** The app may live under a path of another site, such as /ban-hang. The server writes it into <base href>. */
export const BASE = new URL(document.baseURI).pathname.replace(/\/$/, '');
/** The address of a file that the configuration or the server names from the root of the app. */
export const asset = (url: string) => url.startsWith('/') ? BASE + url : url;
