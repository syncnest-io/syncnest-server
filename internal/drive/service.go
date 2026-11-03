//go:generate mockgen -source $GOFILE -destination ./service_mock.go -package $GOPACKAGE
package drive

type Service interface {
	Put()
}
