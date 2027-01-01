# lotolab

Laboratório para brincar com estratégias da Lotofácil: análises do histórico,
gerador de jogos, teste de regras no passado e conferência automática.

O sistema apenas registra e confere jogos. As apostas são feitas nos canais da Caixa.

## Rodando com Docker

```sh
docker compose up -d --build
docker compose logs lotolab   # mostra a senha do primeiro acesso
```

Acesse http://localhost:2000.

## Acesso pela internet (túnel)

Defina `SECURE_COOKIE=true` no arquivo `.env` e suba com o túnel:

```sh
docker compose --profile tunel up -d --build
docker compose logs tunel | grep trycloudflare.com
```

O endereço é temporário e muda quando o túnel reinicia. Quem tiver o link chega à
tela de login, então use senhas fortes. Para desligar: `docker compose stop tunel`.

## Rodando sem Docker

Requer Go 1.22+ e Node 20+.

```sh
make run
```

## Primeiro acesso

Se `ADMIN_PASSWORD` não for informada, uma senha é gerada e mostrada no log.
Troque em **Conta** e crie as contas das outras pessoas em **Administração**.

## Configuração

| Variável | Padrão | Descrição |
|---|---|---|
| `ADDR` | `127.0.0.1:2000` | endereço do servidor |
| `DB_PATH` | `lotolab.db` | arquivo do banco SQLite |
| `ADMIN_USER` / `ADMIN_PASSWORD` | `admin` / gerada | primeiro administrador |
| `AUTO_SYNC` | `true` | busca resultados na Caixa a cada hora |
| `SECURE_COOKIE` | `false` | use `true` quando houver HTTPS |
| `SIGNUP` | `true` | permite criar conta na tela de login |
| `PRICE` / `PIX_KEY` / `CONTACT` | `R$ 9,90` / vazio | dados exibidos na tela de planos |
| `TRUST_PROXY` | `false` | `true` apenas atrás do túnel ou proxy, para limitar tentativas por visitante |
| `BIND` | `127.0.0.1` | somente Docker Compose: `0.0.0.0` libera na rede local |

Para publicar na internet, coloque um proxy com HTTPS na frente e use `SECURE_COOKIE=true`.

## Planos

| Plano | Inclui |
|---|---|
| Grátis | até 3 jogos por concurso com as regras padrão, análises e conferência do último concurso |
| Completo | todas as regras, até 50 jogos, teste no histórico e histórico completo |

A liberação é manual: depois de receber o pagamento, use **+30 dias** em **Administração**.

## Resultados

Os resultados são buscados automaticamente. Em **Administração** também é possível
buscar na hora, enviar a planilha `.xlsx` ou digitar o sorteio.

Os prêmios são estimados: 11, 12 e 13 acertos pagam R$ 7, 14 e 35; 14 e 15 usam
o rateio do concurso.

## Desenvolvimento

```sh
go run .                     # API em :2000
cd web && npm run dev        # interface com recarga automática
make test
```
