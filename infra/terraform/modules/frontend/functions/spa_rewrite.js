// CloudFront Function (runtime cloudfront-js-2.0), viewer request, attached
// to the S3 behavior only. Single page app routing: a path whose last
// segment has no file extension (/, /budget, /settings/accounts) is an app
// route that React Router handles in the browser, so S3 must return
// index.html for it. Paths with an extension (/assets/index-abc.js, /sw.js)
// are real files and pass through unchanged.
//
// /api/* never reaches this function: that behavior goes to the API origin
// and has no function attached, so an API 404 stays the API's JSON 404.
function handler(event) {
  var request = event.request;
  var uri = request.uri;
  var lastSegment = uri.substring(uri.lastIndexOf("/") + 1);

  if (lastSegment.indexOf(".") === -1) {
    request.uri = "/index.html";
  }

  return request;
}
