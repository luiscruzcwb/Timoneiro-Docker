# Agente Remoto

O Agente Timoneiro é um binário leve que roda em um host Docker remoto e expõe uma API HTTP mínima. A instância principal do Timoneiro se conecta a essa API para monitorar containers naquele host sem precisar expor o socket Docker diretamente pela rede.

## Por Que Usar o Agente?

Expor o socket Docker via TCP (porta 2375) sem TLS é um sério risco de segurança: concede acesso root completo ao host. O Agente resolve isso ao:

- Rodar localmente no host remoto com acesso ao socket Docker via socket Unix
- Expor apenas uma API mínima (listar containers, inspecionar, verificar manifests, atualizar/reverter um container específico) — não é um proxy da API completa do Docker
- Exigir um Bearer token em cada requisição
- Limitar as requisições (60/minuto por IP) para prevenir abusos

## Configuração

### No Host Remoto

Faça o pull e execute o agente:

```bash
docker run -d \
  --name timoneiro-agent \
  --restart unless-stopped \
  -p 1895:1895 \
  -v /var/run/docker.sock:/var/run/docker.sock \
  -e TIMONEIRO_AGENT_TOKEN=seu-token-secreto \
  ghcr.io/luiscruzcwb/timoneiro-agent
```

Ou com Docker Compose:

```yaml
services:
  timoneiro-agent:
    image: ghcr.io/luiscruzcwb/timoneiro-agent:latest
    container_name: timoneiro-agent
    restart: unless-stopped
    ports:
      - "1895:1895"
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock
    environment:
      - TIMONEIRO_AGENT_TOKEN=seu-token-secreto
```

### Variáveis de Ambiente do Agente

| Variável | Obrigatório | Padrão | Descrição |
|----------|-------------|--------|-----------|
| `TIMONEIRO_AGENT_TOKEN` | ✅ | - | Bearer token para autenticação |
| `TIMONEIRO_AGENT_PORT` | ❌ | `1895` | Porta em que o agente escuta |

### No Timoneiro

1. Acesse **Configurações** → **Ambientes** → **Adicionar**
2. Selecione **Tipo: Agente**
3. Defina o **Host** como `http://host-remoto:1895` (ou `https://` com proxy reverso)
4. Insira o mesmo token configurado no agente
5. Clique em **Testar conexão** → **Salvar**

## Atualização do Próprio Agente

O Timoneiro também mantém o agente atualizado, como qualquer outro container do host. Como o agente não pode se recriar enquanto está rodando, ele entrega essa tarefa a um container auxiliar de curta duração (`timoneiro-agent-updater-<n>`), criado a partir da imagem do próprio agente:

1. O agente baixa a imagem nova, inicia o auxiliar e responde na hora.
2. O auxiliar para o agente antigo e cria o novo com a mesma configuração (portas, volumes, variáveis, política de reinício).
3. Se não conseguir criar o novo, ele **recoloca o agente na imagem anterior**, para o host nunca ficar sem agente.
4. O Timoneiro espera o agente voltar antes de registrar a atualização como concluída.

O auxiliar se remove ao terminar. Se algo der errado, ele fica parado no host para você ver o motivo com `docker logs timoneiro-agent-updater-<n>`.

> Agentes de versões anteriores não sabem se atualizar sozinhos. Para eles, o Timoneiro não aprova a atualização automaticamente e, se você clicar em atualizar, mostra como fazer à mão. Atualize esses agentes uma vez no host (`docker compose pull && docker compose up -d`); daí em diante eles se atualizam sozinhos.

Para que o Timoneiro **nunca** mexa no agente, adicione a label `dev.timoneiro.enable=false` ao container dele. A label vale para qualquer container, tanto em hosts locais quanto em hosts com agente.

## Recomendações de Segurança

1. **Use HTTPS**: Coloque o agente atrás de um proxy reverso com TLS. Nunca use HTTP puro pela internet pública.
2. **Gere um token forte**: Use no mínimo 32 bytes aleatórios: `openssl rand -hex 32`
3. **Bloqueie a porta no firewall**: Permita conexões de entrada apenas a partir do IP do servidor Timoneiro

## Referência da API do Agente

O agente expõe os seguintes endpoints (todos requerem `Authorization: Bearer <token>`):

| Método | Caminho | Descrição |
|--------|---------|-----------|
| `GET` | `/health` | Verificação de saúde: retorna a versão da API Docker |
| `GET` | `/containers` | Listar containers em execução |
| `GET` | `/containers/{id}/inspect` | Inspecionar um container (variáveis de ambiente removidas) |
| `GET` | `/containers/{id}/stats` | Uso atual de CPU, memória, rede e PIDs do container |
| `GET` | `/images/{name}/manifest` | Verificar manifest/digest de imagem |
| `GET` | `/images/{id}/inspect` | Inspecionar uma imagem local |
| `POST` | `/containers/{id}/update` | Fazer pull da imagem atual e recriar o container (pull + stop + recreate) |
| `POST` | `/containers/{id}/rollback?image=<imagem-anterior>` | Reverter o container para uma imagem anterior |

> O painel de CPU e memória ao vivo da tela **Containers** depende do endpoint `/stats`. Se o agente for de uma versão anterior, o painel mostra o estado do container e pede para atualizar o agente.

Os dois endpoints `POST` executam a atualização de verdade no host remoto — por isso o mount do socket Docker precisa ser leitura-e-escrita (sem `:ro`). Eles não expõem a API do Docker de forma genérica: só operam sobre o container indicado pelo `{id}`, com timeout de 5 minutos.
