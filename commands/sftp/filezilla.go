package sftp

import (
	"encoding/base64"
	"encoding/xml"
	"os"
	"path/filepath"

	"github.com/spl33t/srvx/srvx-go/internal/platform"
	"github.com/spl33t/srvx/srvx-go/internal/project"
)

type siteFile struct {
	XMLName xml.Name `xml:"FileZilla3"`
	Site    sftpSite `xml:"Servers>Server"`
}

type sftpSite struct {
	Host      string        `xml:"Host"`
	Port      int           `xml:"Port"`
	Protocol  int           `xml:"Protocol"`
	Type      int           `xml:"Type"`
	User      string        `xml:"User"`
	LogonType int           `xml:"Logontype"`
	Keyfile   string        `xml:"Keyfile,omitempty"`
	Password  *sitePassword `xml:"Pass,omitempty"`
	Name      string        `xml:"Name"`
	LocalDir  string        `xml:"LocalDir"`
}

type sitePassword struct {
	Encoding string `xml:"encoding,attr"`
	Data     string `xml:",chardata"`
}

func filezillaProfile(dir string, cfg project.Config, password string) error {
	site := sftpSite{Host: cfg.Server, Port: cfg.Port, Protocol: 1, User: cfg.User, Name: "srvx", LocalDir: cfg.Dir, LogonType: 2}
	if cfg.Key != "" {
		site.LogonType, site.Keyfile = 5, cfg.Key
	} else if password != "" {
		site.LogonType = 1
		site.Password = &sitePassword{"base64", base64.StdEncoding.EncodeToString([]byte(password))}
	}
	path := filepath.Join(dir, "filezilla")
	if err := os.Mkdir(path, 0700); err != nil {
		return err
	}
	data, err := xml.MarshalIndent(siteFile{Site: site}, "", "  ")
	if err != nil {
		return err
	}
	_, err = platform.WriteTemp(path, "sitemanager.xml", append([]byte(xml.Header), data...))
	return err
}
