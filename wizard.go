package main

import (
	"errors"
	"net/http"
)

type setupRequest struct {
	Network  string `json:"network,omitempty"`
	Node     *Node  `json:"node,omitempty"`
	Source   string `json:"source,omitempty"`
	Complete bool   `json:"complete,omitempty"`
}

func (c Config) needsSetup() bool {
	return c.Setup == "started" || c.Setup == "" && len(c.Nodes) == 0
}

// Commit the first node and download choice together. Never replace existing nodes.
func (a *App) setup(w http.ResponseWriter, r *http.Request) {
	var s setupRequest
	if r.Header.Get("If-Match") == "" || decode(r.Body, &s) != nil || s.Complete == (s.Node != nil) {
		http.Error(w, "请刷新向导后重试", 400)
		return
	}
	a.edit(w, r, func(c *Config) error {
		if s.Complete {
			if len(c.Nodes) == 0 {
				return errors.New("请先添加节点")
			}
			c.Setup = "done"
			return nil
		}
		if len(c.Nodes) != 0 {
			return errors.New("已保存节点，请继续设置或到节点管理修改")
		}
		if s.Network != "" && s.Network != c.Network {
			if e := c.setNetwork(s.Network, a.firewall.Available); e != nil {
				return e
			}
		}
		if s.Node.usesTraversal() && (s.Network != "" || s.Node.Forward == "") {
			s.Node.Forward = networkForward(c.Network)
		}
		prepareNode(s.Node)
		if s.Node.Managed {
			c.Box.Source = s.Source
		}
		c.Nodes = []Node{*s.Node}
		c.Setup = "started"
		return nil
	})
}

func (m *menu) credentialHelp(provider string) {
	if provider == "cf" {
		m.say(`① https://dash.cloudflare.com/sign-up 注册并验证邮箱。打开 Workers & Pages，设置 workers.dev 子域，无需买域名。
② 在控制台搜索 Copy account ID，复制 32 位账号 ID。
③ https://dash.cloudflare.com/profile/api-tokens → Create Token → Start from scratch → Account policy。
   只选目标账号，给 Workers Scripts 和 Workers KV Storage 各加 Edit 权限。设置短有效期，确认后复制一次性显示的令牌。请勿用 Global API Key。`)
	} else {
		m.say(`① https://aws.amazon.com/ 注册国际账号，验证邮箱、电话，按提示填付款资料。激活后开启多因素验证和预算提醒。
② 选择新加坡 ap-southeast-1。已有授权的 AWS 访问门户用户，选账号 → 角色旁的 Access keys → 复制临时凭据三项。
③ 有专用 IAM 部署用户时，在 IAM → Users → 用户名 → Security credentials → Create access key 获取前两项。
   需有创建堆栈和其中资源的权限。不要用根账号密钥。没有授权身份可返回，选控制台模板，无需提供 AWS 密钥。`)
	}
	m.say("安装包 docs/CLOUD.md 有逐步说明。请在私密终端操作，完成后撤销部署凭据。")
}

func (m *menu) wizard() error {
	m.say("\nGoHomeEasy · 回家配置向导　回车接受默认值，/q 暂停，菜单 9 继续。")
	if len(m.cfg.Nodes) == 0 {
		if m.cfg.Network == "" {
			m.say("1/5　设备设置　保存首个节点时一起生效。")
			m.cfg.Network = m.chooseNetwork()
			if m.cancel || m.cfg.Network == "" {
				return nil
			}
		}
		m.say("2/5　准备家庭节点　没有公网 IP 也能尝试直连，无需购买域名。")
		quick := m.choose("家里已有代理服务吗？", 1, "没有，自动安装 sing-box 并配置 SS（推荐）", "已有代理或需要自己选择协议", "稍后再说，进入主菜单")
		if quick == 0 || quick == 3 {
			return nil
		}
		source := m.cfg.Box.Source
		if quick == 1 {
			choice := m.choose("从哪里安装 sing-box？自动匹配 "+platform(), choiceIndex(source, []string{"github", "cn", "system"}), "GitHub 官方（推荐）", "国内镜像 ghproxy.net（GitHub 下载慢时选，校验官方摘要）", "复用系统已有的 sing-box，省去下载与额外存储")
			if choice == 0 {
				return nil
			}
			source = []string{"", "github", "cn", "system"}[choice]
		}
		m.wizardSource = source
		m.cfg.Box.Source = source
		err := m.node(Node{}, quick == 1)
		m.wizardSource = ""
		if err != nil || m.cancel {
			return err
		}
		if err = m.refresh(); err != nil || m.offline != nil {
			return errors.Join(err, m.offline)
		}
		if len(m.cfg.Nodes) == 0 {
			return nil
		}
	} else {
		m.say("2/5　沿用已保存的节点。")
	}
	for !m.cancel {
		m.say("\n3/5　检查家里这端 · sing-box %s", m.status.Singbox)
		m.list()
		m.say("首次下载和获取地址需要时间。拿到地址后，还要用手机流量实测。")
		choices := []string{"继续设置手机订阅", "刷新状态", "检测 NAT 类型（UDP）"}
		for _, n := range m.cfg.Nodes {
			if n.Mode == "lucky" {
				choices = append(choices, "获取同机 Lucky 通知模板")
				break
			}
		}
		step := m.choose("接下来", 1, choices...)
		if step == 1 {
			break
		}
		if step == 3 {
			natCLI(defaultProbe)
		}
		if step == 4 {
			if err := m.link(3); err != nil {
				return err
			}
		}
		if m.cancel {
			return nil
		}
		if err := m.refresh(); err != nil || m.offline != nil {
			return errors.Join(err, m.offline)
		}
	}
	m.say("\n4/5　让手机找到家 · 云端只保存节点地址和凭据，文件直连传输。")
	if m.status.Deployment.Running {
		m.say("%s · %s，请稍后继续。", m.status.Deployment.Name, m.status.Deployment.Message)
		return nil
	}
	if m.cfg.Cloud.URL == "" {
		if m.status.Deployment.Message != "" {
			m.say("上次部署 %s · %s", m.status.Deployment.Name, m.status.Deployment.Message)
		}
		m.say("家里或手机常在中国大陆，建议 AWS 新加坡。两端都在大陆以外且能访问 workers.dev，建议 Cloudflare。已有可用服务直接接入。")
		choice := m.choose("如何连接云端？", 1, "AWS 新加坡 · 自动部署", "Cloudflare · 自动部署", "已有云端 · 填写地址和密钥", "AWS 控制台模板 · 无需交给程序 AWS 凭据", "暂时只配置本机")
		var err error
		switch choice {
		case 0:
			return nil
		case 1, 2:
			err = m.provision([]string{"", "aws", "cf"}[choice], true, true)
		case 3, 4:
			if choice == 4 {
				m.say("按安装包 docs/CLOUD.md 在新加坡 CloudFormation 上传 docs/GoHomeEasy-AWS.json。请保管生成的两把密钥，部署后在 Outputs 复制 URL。")
				if !m.confirm("在私密屏幕生成并显示两把密钥？") {
					return nil
				}
				m.say("WriteKey / SECRET_KEY  %s\nReadKey / READ_KEY     %s", token(), token())
			}
			u := m.line("自己的云端 HTTPS 地址", "", false)
			key := m.line("写入密钥 SECRET_KEY（不回显）", "", true)
			read := m.line("读取密钥 READ_KEY（不回显，可回车稍后输入）", "", true)
			if !m.confirm("确认向 " + u + " 同步所有可用节点和代理凭据？") {
				return nil
			}
			if u == "" || key == "" {
				return errors.New("请填写地址和写入密钥")
			}
			err = m.call("PUT", "cloud", Cloud{URL: u, Key: key, ReadKey: read}, nil)
		}
		if err != nil || m.cancel {
			return err
		}
		if err = m.refresh(); err != nil || m.offline != nil {
			return errors.Join(err, m.offline)
		}
		if choice != 5 && m.cfg.Cloud.URL == "" {
			return nil
		}
	}
	m.say("\n5/5　手机验证 · 云端 %s", m.status.Cloud)
	if m.cfg.Cloud.URL != "" {
		m.say("等已同步至少一个节点，在客户端添加订阅。默认 Clash / Mihomo 代理集合。关闭 Wi-Fi，选中回家节点，打开 NAS 内网地址。")
		if m.confirm("现在生成私密订阅链接和二维码？") {
			if err := m.link(1); err != nil {
				return err
			}
		}
	} else {
		m.say("已保存本机设置。手机还不能从外网刷新订阅，可用菜单 9 补充云端。")
	}
	if m.cancel {
		return nil
	}
	if err := m.call("PUT", "setup", setupRequest{Complete: true}, nil); err != nil {
		return err
	}
	m.say("向导已完成。菜单 5 可重新生成链接，菜单 6 可诊断。")
	return nil
}
