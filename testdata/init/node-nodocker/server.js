const http = require("node:http");

http.createServer((request, response) => {
  response.writeHead(request.url === "/health" ? 200 : 404);
  response.end("ok");
}).listen(process.env.PORT || 3000, "0.0.0.0");
