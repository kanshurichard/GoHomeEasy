package main

import "errors"

// Network is a device-wide choice. Keep the resolved forwarding mode on each
// traversal node for the firewall worker and compatibility with earlier configs.
type networkRequest struct {
	Network string `json:"network"`
}

func (n Node) usesTraversal() bool {
	return n.Mode == "tcp" || n.Mode == "udp"
}

func validNetwork(value string) bool {
	switch value {
	case "router", "openwrt", "manual", "upnp":
		return true
	}
	return false
}

func networkForward(value string) string {
	if value == "router" {
		return ""
	}
	return value
}

// A legacy node or a single-node redirect command can have a different rule.
// Preserve it on edits until the owner explicitly applies global settings.
func (c Config) forwardFor(id string) string {
	if i := c.index(id); i >= 0 && c.Nodes[i].usesTraversal() {
		return c.Nodes[i].Forward
	}
	return networkForward(c.Network)
}

func (c *Config) setNetwork(value string, available bool) error {
	if !validNetwork(value) {
		return errors.New("请选择安装设备和端口转发方式")
	}
	if value == "openwrt" && !available {
		return errors.New("OpenWrt 防火墙服务尚未就绪，请稍后重试或选择手动转发")
	}
	c.Network = value
	for i := range c.Nodes {
		if c.Nodes[i].usesTraversal() {
			c.Nodes[i].Forward = networkForward(value)
		}
	}
	return nil
}
