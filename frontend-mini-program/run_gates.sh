#!/bin/bash
cd /d/xinjian/project/塑链/frontend-mini-program
C:/nvm4w/nodejs/pnpm test:coverage > gate1.log 2>&1
echo $? > gate1.exit
C:/nvm4w/nodejs/pnpm typecheck > gate2.log 2>&1
echo $? > gate2.exit
C:/nvm4w/nodejs/pnpm build > gate3.log 2>&1
echo $? > gate3.exit
