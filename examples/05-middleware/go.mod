module example.com/middleware

go 1.27

replace github.com/coregx/fursy => ../..

require (
	github.com/coregx/fursy v0.7.1
	github.com/golang-jwt/jwt/v5 v5.4.0
)

require golang.org/x/time v0.16.0 // indirect
