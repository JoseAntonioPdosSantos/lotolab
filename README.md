# lotolab

Laboratório para brincar com estratégias das loterias da Caixa: análises do histórico,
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
| `CUTOFF_HOUR` | `19` | hora de Brasília em que deixa de aceitar jogos no dia do sorteio (sorteio de domingo fecha sábado às 22h) |
| `SMTP_URL` / `MAIL_FROM` | vazio | envio do aviso de conferência, ex.: `smtp://usuario:senha@servidor:587` ou `smtps://…:465`; vazio desliga |
| `TRUST_PROXY` | `false` | `true` apenas atrás do túnel ou proxy, para limitar tentativas por visitante |
| `BIND` | `127.0.0.1` | somente Docker Compose: `0.0.0.0` libera na rede local |

Para publicar na internet, coloque um proxy com HTTPS na frente e use `SECURE_COOKIE=true`.

## Modalidades

Lotofácil, Mega-Sena, Quina, Lotomania, Dupla Sena, Dia de Sorte e Timemania.
O Mês da Sorte e o Time do Coração não são conferidos.

Os preços das apostas estão em `internal/loto/game.go`; atualize quando houver reajuste.
O histórico embutido fica em `data/`.

## Idade e perfil

O cadastro pergunta se a pessoa tem 18 anos ou mais; é uma declaração, não uma verificação.
Depois de criar a conta, dá para informar foto, nome, data de nascimento, telefone e cidade,
tudo opcional. Uma data de nascimento de menor bloqueia a conta, e o administrador pode liberar
em caso de erro de digitação.

## Mural

Em **Perfil**, cada pessoa escolhe não publicar (padrão), publicar como anônimo ou com apelido e
foto. Entram os jogos conferidos que foram salvos antes do sorteio, menos os marcados como privados
em **Meus jogos**, até 3 por pessoa em cada concurso. O mural é público (endereço `/#mural`), não
mostra valores em dinheiro e informa quantos jogos da plataforma foram conferidos no concurso. O
administrador pode remover um jogo, e o dono não consegue recolocar. Quem tem conta pode reagir aos
jogos dos outros com "Boa sorte", "Parabéns" ou "Quase!"; não há comentários livres.

## Planos

| Plano | Inclui |
|---|---|
| Grátis | até 3 jogos por concurso de cada modalidade, com as regras padrão, análises e conferência do último concurso |
| Completo | todas as regras, até 50 jogos, teste no histórico e histórico completo |

A liberação é manual: depois de receber o pagamento, use **+30 dias** em **Administração**.

## Resultados

Os resultados são buscados automaticamente. Com `SMTP_URL` definida, quem marcar a opção em
**Meus jogos** recebe um e-mail quando os jogos são conferidos. Em **Administração** também é possível
buscar na hora, enviar a planilha `.xlsx` ou digitar o sorteio.

Os prêmios usam o rateio informado pela Caixa em cada concurso. A planilha `.xlsx`
é aceita apenas para a Lotofácil.

## Desenvolvimento

```sh
go run .                     # API em :2000
cd web && npm run dev        # interface com recarga automática
make test
```
