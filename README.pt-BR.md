Se tiver curiosidade para ver o processo de criação dessa ferramenta [click aqui.](https://zksec.xyz/post/?postuuid=ad9872c5-1fd9-45a7-b3d5-1fcfe7a3286c)
<center>
<img src="icone.png">
</center>

> Ícone gerado com IA. - **Provisório**
---
# O que é o Melisis?

O **Melisis** é um honeypot open source que simula um serviço SSH com o objetivo de detectar, enganar e bloquear acessos de possíveis agentes maliciosos.

> A instalação está temporariamente desativada. O setup.sh termina imediatamente
> e não baixa, instala, configura nem inicia nada. Não execute o honeypot como
> root. Um instalador revisado será documentado em uma tarefa futura.

---

> O nome **Melisis** é um trocadilho com **mel**, a música **Melissa** de **Fullmetal Alchemist** e o nome **Isis**, em referência à Pianista **Isis Vasconcellos**, [referencia](https://www.youtube.com/watch?v=VZ9tSbb1RiQ).
---
## Dependências

O runtime não instala, configura, verifica nem executa o Fail2Ban. O futuro
instalador documentará separadamente os pacotes necessários e a integração com
systemd.

Para rodar o honeypot, você precisa de:

- `fail2ban`
- `wget`
- `curl`
- Um sistema Linux com **systemd**

> O projeto foi desenvolvido com foco em sistemas baseados em Debian, mas funciona em outras distribuições com pequenas adaptações.

---

## Instalação

### Debian / Ubuntu
```bash
sudo apt update    
sudo apt install fail2ban wget curl -y
```
Depois, execute o instalador:
```bash
./setup.sh
```
Ou, se preferir clonar manualmente:
```bash
git clone https://github.com/MrZkexe/Melisis.git
cd pasta    
chmod +x setup.sh    
sudo ./setup.sh
```
---

### Red Hat / CentOS / Fedora
```bash
sudo dnf install epel-release -y    
sudo dnf install fail2ban wget curl -y
```
> Em algumas versões do CentOS/RHEL, o `fail2ban` está no repositório EPEL.

Depois:
```bash
./setup.sh
```
Ou:
```bash
git clone https://github.com/MrZkexe/Melisis.git
cd pasta    
chmod +x setup.sh    
sudo ./setup.sh
```
---

### Arch Linux
```bash
sudo pacman -Syu fail2ban wget curl
```
Depois:
```bash
./setup.sh
```
Ou:
```bash
git clone https://github.com/MrZkexe/Melisis.git
cd pasta    
chmod +x setup.sh    
sudo ./setup.sh
```
---

## Ativando o serviço

A instalação e a inicialização do serviço estão desativadas. Não habilite nem
inicie um serviço a partir deste repositório até que o instalador e a unidade
systemd revisados sejam implementados.

### Hardening systemd proposto

O repositório contém uma unidade proposta em systemd/melisis.service; ela não
é instalada nem ativada por este projeto. Executa /usr/bin/melisis como
melisis:melisis, somente com CAP_NET_BIND_SERVICE, NoNewPrivileges, proteção
estrita do sistema de arquivos, rede IPv4/IPv6 e limites iniciais de 128 MiB
de memória suave, 256 MiB de memória máxima, 50% de CPU, 128 tarefas e 1024
descritores.

Propriedades e modos esperados:

- executável: root:root, 0755;
+ /etc/melisis: root:melisis, 0750;
- configuração: root:melisis, 0640;
- ambos os logs: root:melisis, 0660.

Os diretórios pai não podem ser graváveis por melisis. As regras ReadWritePaths
específicas por arquivo não tornam a rotação de logs automaticamente segura: a
substituição do inode pode interagir com as restrições do systemd. O arquivo
rotacionado deve preservar propriedade, permissões e as garantias de arquivo
regular sem symlink. A rotação deverá ser testada futuramente em uma VM Debian
isolada.

A unidade também aplica RestrictNamespaces, ProtectHostname, visibilidade
invisível de processos, RemoveIPC e MemoryDenyWriteExecute, usando UMask 0077.
MemoryDenyWriteExecute e ProtectProc devem ser validados no Debian 13 com o
kernel e o binário Go finais. A saída é enviada explicitamente ao journald.

Após a instalação, é necessário habilitar e iniciar o serviço do Melisis no **systemd**:
```bash
sudo systemctl enable melisis  
sudo systemctl start melisis
```
### Verificar status
```bash
sudo systemctl status melisis
```
---

### Reiniciar o serviço (após alterar configurações)
```bash
sudo systemctl restart melisis
```
---

### Parar o serviço
```bash
sudo systemctl stop melisis
```
---

## Pós-instalação

Após a instalação, os seguintes arquivos serão criados:

+ `/etc/melisis/melisis.conf` → **Configuração do honeypot**
+ `/var/log/melisis/ban.log` → **Log de bloqueios**
+ `/var/log/melisis/commands.log` -> **Log dos comandos na shellfake**
- `/etc/fail2ban/jail.d/melisis.conf` → **Regras de bloqueio**
- `/etc/fail2ban/filter.d/melisis.conf` → **Filtro utilizado pelo fail2ban**

> Os arquivos mais importantes para o usuário são o de **configuração** e o de **regras de bloqueio**.

---

## Configuração do Melisis

### Arquivo: `/etc/melisis/melisis.conf`
```yaml
[conf]
# Set the IP address of the network interface where you want to run the honeypot>
ip = 0.0.0.0

# Port where the honeypot will run; default is 22 since it simulates SSH and is >
port = 22

# Supported modes: 0, 1 and 2:
# mode 0: extreme mode; bans the IP at any sign of connection to the honeypot po>
# mode 1: deceives scanners by behaving like a legitimate SSH server, but blocks>
# mode 2: allows access to a fake shell and blocks the IP after disconnection
mode = 0
```

### Parâmetros

#### `ip`

Define o endereço IP da interface onde o honeypot será executado.

- `0.0.0.0` → escuta em todas as interfaces (recomendado)
- `127.0.0.1` → apenas local (para testes)
- `IP` específico → escuta apenas naquela interface

---

#### `port`
> Define a porta onde o honeypot será executado.
- `22` (padrão) → mais realista (simula SSH real)
- Outras portas podem ser usadas para testes

> **Atenção:** se você já utiliza SSH na porta 22, será necessário alterar uma das portas.

---
#### `mode`

Define o comportamento do honeypot.

##### Mode 0 — Agressivo

- Bloqueia o IP imediatamente ao detectar qualquer conexão
- Foco total em proteção
- Não coleta muitas informações

---

##### Mode 1 — Engano de scanners

- Simula um servidor SSH legítimo
- Engana ferramentas automatizadas (ex: nmap, bots)
- Bloqueia após comportamento suspeito

---

##### Mode 2 — Interativo com bloqueio

- Permite acesso a um shell falso
- Bloqueia após desconexão

> Melhor equilíbrio entre segurança e coleta de dados

---

## Configuração do Fail2Ban
### Arquivo: `/etc/fail2ban/jail.d/melisis.conf`
```yaml
[melisis]
enabled = false
filter = melisis
logpath = /var/log/melisis/ban.log
backend = polling
usedns = no
maxretry = 3
findtime = 5m
bantime = 24h
action = iptables-allports[name=MelisisHoneypot, chain=INPUT, protocol=all]
```
---

### Explicação

- `enabled` → ativa o monitoramento
- `filter` → define o filtro utilizado
- `logpath` → arquivo de log analisado
- `maxretry` → número de tentativas antes do ban
- `findtime` → intervalo de tempo para contagem
- `bantime` → tempo de bloqueio
- `action` → tipo de bloqueio (todas as portas)

---

## Notas de implantação do Fail2Ban

O template do jail fica desativado por padrão. Usa backend=polling, usedns=no,
maxretry=3, findtime=5m, bantime=24h e a ação iptables-allports na cadeia
INPUT com protocol=all.

O Melisis grava eventos UTC em RFC3339:

2026-12-30T06:15:32Z [BAN_MELISIS] IP: 192.0.2.15

maxretry conta eventos de ban gravados, não tentativas individuais de senha.
Logs antigos sem data são preservados e não são tratados como novos eventos;
nenhuma migração automática é realizada. O Debian 13 normalmente usa
iptables-nft com nf_tables. Em instalações nftables nativas, o administrador
pode substituir a ação por uma ação Fail2Ban compatível. O Melisis nunca
executa comandos de firewall nem recebe CAP_NET_ADMIN.

A rotação deve preservar propriedade, modos e as garantias de arquivo regular
sem symlink. A substituição do inode pode interagir com ReadWritePaths do
systemd.

## Monitoramento

O filtro foi validado com Fail2Ban 1.1.0 no Debian 13 e requer um datepattern
UTC RFC3339 explícito para compatibilidade. Configure ignoreip localmente para
endereços administrativos confiáveis.

Acompanhar logs em tempo real:
IPs que foram banidos
```bash
tail -f /var/log/melisis/ban.log
```
Ver IPs banidos atuais:
```bash
sudo fail2ban-client status melisis
```
Ver tentativas de comandos
```bash
tail -f /var/log/melisis/commands.log
```
Todos o logs em tempo real
```bash
sudo journalctl -u melisis -n 50 -f
```

---

> Considerações finais.
> O Melisis é uma ferramenta simples e eficiente para:
- Detectar ataques automatizados
- Enganar scanners e bots
- Proteger serviços reais
