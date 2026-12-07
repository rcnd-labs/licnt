// Package handlers 는 licnt 의 HTTP 핸들러이다. 요청을 읽어 service 를 부르고 응답으로 바꾼다.
//
// 핸들러는 API 그룹마다 구조체 하나로 둔다. (Collect, Health, 앞으로 Counter, Admin, Stats)
// 구조체는 그 그룹이 쓰는 의존성만 갖고, 그 그룹만 쓰는 보조 함수는 그 구조체의 메서드로 둔다.
// 한 그룹이 다른 그룹의 보조 함수를 부르지 않는다. 여러 그룹이 함께 쓰는 것(StatusOf, HandleError 등)만
// 구조체가 아닌 파일에 둔다.
//
// 라우팅, 미들웨어는 부모 패키지 server 가 맡으며, 이 패키지는 server 를 import 하지 않는다.
package handlers
