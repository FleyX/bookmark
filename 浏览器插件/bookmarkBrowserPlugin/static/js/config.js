var bookmarkHost = "https://bm.fleyx.com";
// var bookmarkHost = "http://localhost:8080";
var bookmarkOrigin = new URL(bookmarkHost).origin;

var version = "0.1.2";

if (typeof window !== "undefined" && typeof axios !== "undefined") {
  axios.defaults.baseURL = bookmarkHost + '/bookmark/api';
  axios.defaults.headers.post['Content-Type'] = 'application/json';
  axios.defaults.headers.put['Content-Type'] = 'application/json';
}
