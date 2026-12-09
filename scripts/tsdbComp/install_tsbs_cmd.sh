#!/bin/bash

scriptDir=$(dirname $(readlink -f $0))
cfgfile="test.ini"
# export DEBUG=true

cd ${scriptDir}
source ${scriptDir}/logger.sh
source ${scriptDir}/common.sh
parse_ini ${cfgfile}

log_info "Install path: ${installPath}"

# Keep in sync with Dockerfile / .github/workflows/go.yml (Go 1.27.4) and
# the `go 1.25.0` minimum in go.mod. Go < 1.25 cannot parse the godebug line.
required_version="1.27.4"

function version_ge {
  # sort -V gives numeric-aware ordering: version_ge 1.27.4 1.9 -> true
  [ "$(printf '%s\n%s\n' "$2" "$1" | sort -V | head -n1)" = "$2" ]
}

function set_go_proxy {
  curl --max-time 10 --silent --head https://proxy.golang.org | grep "HTTP/2 200"
  if [ $? -ne 0 ]; then
      log_info "Using cn domestic proxy: https://goproxy.cn"
      go env -w GOPROXY=https://goproxy.cn,direct
      export GO111MODULE=on
  else
      export GO111MODULE=on
      log_info "Using international proxy: https://proxy.golang.org"
  fi
}


function check_go_version {
  go_version=$(go version 2>/dev/null)
  if [[ -z "$go_version" ]]; then
      log_info "Go is not installed. Proceeding with installation..."
      return 1
  else
      log_info "Go is already installed. Version: $go_version"
      installed_version=$(echo "$go_version" | awk '{print $3}' | sed 's/go//')

      if ! version_ge "$installed_version" "$required_version"; then
          log_error "Installed Go version ($installed_version) is less than the required version ($required_version)."
          log_error "Please uninstall the existing Go version and remove Go environment variables before proceeding."
          exit 1
      else
          log_info "Installed Go version ($installed_version) meets the requirement. No need to reinstall."
          return 0
      fi
  fi
}

# install go env
function install_go_env {
  log_info "============= Installing Go and setting Go environment ============="
  log_info "Install path: ${installPath}"
  check_go_version
  if [ $? -eq 0 ]; then
      log_info "Go environment is already set up. Skipping installation."
      return 0
  fi

  version="${required_version}"
  go_tar="go${version}.linux-amd64.tar.gz"
  # Official checksum: https://go.dev/dl/?mode=json (go1.27.4 linux/amd64)
  expected_sha256="7226736c2339719cda28fbf3a54d71aa63bcefe376e98cef00034268dab24840"

  log_debug "Installing Go version ${version}"

  cd ${installPath}
  if [ "${osType}" == "centos" ];then
    yum install -y  curl wget
  elif [ "${osType}" == "ubuntu" ];then
    apt install wget curl -y
  else
    log_error "OS type not supported"
  fi

  if [ ! -f "${go_tar}"  ] ;then
      wget -q https://golang.google.cn/dl/${go_tar} || { log_error "Failed to download ${go_tar}"; exit 1; }
  fi

  # 计算文件的实际 SHA256 值
  actual_sha256=$(sha256sum "${go_tar}" | awk '{print $1}')

  # 比较实际 SHA256 值和预期 SHA256 值
  if [[ "$actual_sha256" != "$expected_sha256" ]]; then
      log_error "SHA256 check error! Actual SHA256: $actual_sha256, Expected SHA256: $expected_sha256"
      exit 1
  else
      log_debug "SHA256 check successful, checksums match."
  fi

  tar -xf "${go_tar}" || { log_error "Failed to extract ${go_tar}"; exit 1; }

  log_debug "add go to PATH"
  GOROOT=${installPath}/go
  goPar=`grep -w "GOROOT=${installPath}/go"  /root/.bashrc`
  export PATH=$GOROOT/bin:$PATH
  if [[ -z ${goPar} ]];then
      echo -e  "\n# GOROOT\nexport GOROOT=${installPath}/go\n" >> /root/.bashrc
      echo -e  'export PATH=$GOROOT/bin:$PATH\n' >> /root/.bashrc
  else 
      log_debug "GOROOT is already added to PATH in /root/.bashrc"      
  fi 

  set_go_proxy


  log_debug "GOPATH: ${GOPATH}"
  if [[ -z "${GOPATH}" ]];then
      log_info "add go path to PATH and set GOPATH"
      export GOPATH=$(go env GOPATH)
      export PATH=$(go env GOPATH)/bin:$PATH
      gopathPar=$(grep -w "PATH=\$PATH:\$GOPATH/bin"  /root/.bashrc)
      if [[ -z ${gopathPar} ]];then
        echo -e  '\nexport GOPATH=$(go env GOPATH)\nexport PATH=$PATH:$GOPATH/bin\n' >> ~/.bashrc
      fi
  else
      log_debug "GOPATH is already set"
  fi

  log_debug "now GOPATH is $GOPATH and PATH is $PATH"
  log_info "Go environment setup complete"
}

# compile one tsbs command; any failure aborts the whole installation
function build_tsbs_binary {
  local dir=$1
  local bin=$2
  mkdir -p "${GOPATH}/bin" || exit 1
  ( cd "${installPath}/tsbs/cmd/${dir}" && go build && cp "${bin}" "${GOPATH}/bin/" ) \
    || { log_error "Failed to build ${bin}"; exit 1; }
}

# compile tsbs
function install_tsbs {
  log_info "============= Installing TSBS ============="
  log_info "Install path: ${installPath}, operation mode: ${operation_mode}, query formats: ${query_formats}, load formats: ${load_formats}"
  if ! command -v go >/dev/null 2>&1; then
      log_error "Go is not available. Run install_go_env first."
      exit 1
  fi
  GOPATH=$(go env GOPATH)
  if [[ -z ${GOPATH} ]];then
      GOROOT=${installPath}/go
      export PATH=$GOROOT/bin:$PATH
      export GOPATH=$(go env GOPATH)
      export PATH=$GOPATH/bin:$PATH
  else
      export GOPATH=$(go env GOPATH)
      export PATH=$GOPATH/bin:$PATH
      log_debug "Go is already installed and GOPATH is set"
  fi

 # add go path to PATH in /root/.bashrc
  gopathPar=$(grep -w "PATH=\$PATH:\$GOPATH/bin"  /root/.bashrc)

  if [[ -z ${gopathPar} ]];then
    echo -e  '\nexport PATH=$PATH:$GOPATH/bin\n' >> ~/.bashrc
  else
    log_debug "${GOPATH}/bin is already in PATH"
  fi

  # set go proxy
  set_go_proxy

  log_debug "now GOPATH is $GOPATH and PATH is $PATH"
  log_debug "Installing TSBS dependencies"

  # go get github.com/timescale/tsbs
  # go mod tidy
  # cd ${GOPATH}/pkg/mod/github.com/timescale/tsbs*/ && make

  log_debug "Building TSBS binaries"
  [ -d "${GOPATH}/bin" ] || mkdir -p ${GOPATH}/bin/

  build_tsbs_binary tsbs_generate_data tsbs_generate_data
  build_tsbs_binary tsbs_generate_queries tsbs_generate_queries

  db_list=$(get_db_set "${operation_mode}" "${query_formats}" "${load_formats}")
  for db in $db_list; do
    log_debug "Building TSBS binaries for $db"
    if [[ "$db" == "TDengine" ]]; then
        build_tsbs_binary tsbs_load_tdengine tsbs_load_tdengine
        build_tsbs_binary tsbs_run_queries_tdengine tsbs_run_queries_tdengine
    elif [[ "$db" == "TDengineStmt2" ]]; then
        build_tsbs_binary tsbs_load_tdenginestmt2 tsbs_load_tdenginestmt2
        build_tsbs_binary tsbs_run_queries_tdengine tsbs_run_queries_tdengine
    elif [[ "$db" == "influx" ]]; then
        build_tsbs_binary tsbs_load_influx tsbs_load_influx
        build_tsbs_binary tsbs_run_queries_influx tsbs_run_queries_influx
    elif [[ "$db" == "influx3" ]]; then
        build_tsbs_binary tsbs_load_influx3 tsbs_load_influx3
        build_tsbs_binary tsbs_run_queries_influx3 tsbs_run_queries_influx3
    elif [[ "$db" == "timescaledb" ]]; then
        build_tsbs_binary tsbs_load_timescaledb tsbs_load_timescaledb
        build_tsbs_binary tsbs_run_queries_timescaledb tsbs_run_queries_timescaledb
    fi
  done

  log_info "TSBS installation complete and TSBS binaries are located in ${GOPATH}/bin/"
  log_debug "$(ls ${GOPATH}/bin/)"

}

#install_go_env
#install_tsbs