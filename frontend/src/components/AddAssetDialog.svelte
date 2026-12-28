<script>
  import { jumpPath, jumpOptionsFor } from '../lib/sshRoute.js';
  import DatabaseTypePicker from './DatabaseTypePicker.svelte';
  import { jdbcProducts, jdbcProduct, jdbcDriverId, isFileDatabase } from '../lib/jdbcProducts.js';
  import Dialog from './ui/Dialog.svelte';
  import { assetsStore } from '../stores.js';
  import { buildJDBCConnectionOptions } from '../lib/jdbcConnectionOptions.js';
  import { databaseTypeRequiresUsername, databaseTypeRequiresPassword, databaseTypeSupportsAuthNone, isNativeDatabaseType } from '../lib/nativeDatabaseTypes.js';
  import { createBlankConnectionFormData } from '../lib/connectionFormData.js';
  import { shouldApplyClone } from '../lib/cloneDialogState.js';
  import { shouldResetBlankConnectionForm } from '../lib/connectionDialogRequest.js';
  import { shouldApplyEditConnectionResult, shouldLoadEditConnection } from '../lib/editConnectionLoadState.js';
  import { defaultAssetTypeForDomain, resolveAssetDomain } from '../lib/assetDomain.js';
  import { groupDatabaseTypesByCategory } from '../lib/databaseTypeCatalog.js';
  import { applyPreferredGroupToFormData, resolvePreferredConnectionGroup } from '../lib/assetGroupTree.js';
  import { TERMINAL_CHARSET_OPTIONS, normalizeTerminalCharset } from '../lib/terminalCharset.js';
  import { buildDockerMetadata } from '../lib/dockerTransport.js';
  import {
    TUNNEL_RULE_KINDS,
    buildTunnelRulesPayload,
    newTunnelRule,
    ruleNeedsTarget,
    tunnelRulesFromAsset,
    validateTunnelRules
  } from '../lib/tunnelRules.js';

  export let isOpen = false;
  export let onAdd = () => {};
  export let onUpdate = () => {};
  export let editingAsset = null;
  export let cloningAsset = null;
  export let dialogRequestVersion = 0;
  export let preferredDomain = 'all';
  export let preferredGroup = '';
  // 打开参数：{ assetType: 'docker', transport: 'ssh', sshConnectionId, name }
  export let defaults = null;

  let assetType = 'ssh';
  let dockerTransport = 'local'; // local | ssh | tcp
  let dockerSshConnectionId = '';
  let dockerExtraMetadata = {}; // 编辑时保留 socket_path / remote_socket / cli_fallback / tls
  let tunnelRules = [newTunnelRule('local')];
  let tunnelServerId = '';
  let tunnelError = '';
  let sshConnections = [];
  let jumpId = '';
  let jumpSecrets = {};
  let autoReconnect = false;
  $: jumpOptions = jumpOptionsFor(sshConnections, editingAsset?.id);
  $: jumpSteps = selectedJump ? jumpPath(sshConnections, selectedJump.id) : [];
  $: selectedJump = jumpOptions.find(c => c.id === jumpId);
  let sshConnectionsLoaded = false;
  const dockerTransportOptions = [
    { value: 'local', label: '本机', help: '连接本机 Docker（默认 socket）' },
    { value: 'ssh', label: 'SSH', help: '通过已保存的 SSH 连接访问远端 Docker' },
    { value: 'tcp', label: 'TCP', help: '直连 Docker TCP 端点（如 2375）' }
  ];
  let authType = 'password';
  let testingConnection = false;
  let testResult = '';
  let savingConnection = false;
  let showPassword = false;
  let showPassphrase = false;
  let editingAssetLoaded = false; // Flag to prevent reloading data
  let wasOpen = false; // Track previous open state
  let appliedCloningAsset = null;
  let resetEditingAssetId = null;
  let appliedDialogRequestVersion = 0;
  let appliedPreferredGroupVersion = -1;
  const labelClass = 'block text-xs font-medium ops-field-label mb-1';
  const inputClass = 'w-full px-3 py-1.5 ops-input border rounded-md text-xs focus:outline-none focus:ring-2 transition-all';
  const passwordInputClass = `${inputClass} pr-10`;
  const choiceClass = (active) => `p-2 rounded-lg border-2 transition-all ops-choice ${active ? 'ops-choice-active' : ''}`;
  const authChoiceClass = (active) => `flex-1 px-3 py-1.5 rounded-md border-2 transition-all ops-choice ${active ? 'ops-choice-active' : ''}`;
  let browsingTypes = false;
  $: if (!isOpen) browsingTypes = false;
  // 同一轮先判断是否为新请求，再更新上一次的状态，避免响应式赋值提前覆盖旧值。
  $: {
    if (wasOpen && !isOpen) {
      resetForm();
      editingAsset = null;
      cloningAsset = null;
      appliedCloningAsset = null;
    } else if (isOpen) {
      const newRequest = shouldResetBlankConnectionForm({
        isOpen,
        requestVersion: dialogRequestVersion,
        appliedRequestVersion: appliedDialogRequestVersion,
        editingAsset,
        cloningAsset
      });
      if (newRequest || (!wasOpen && !editingAsset && !cloningAsset)) resetForm();
      if (!wasOpen && editingAsset) editingAssetLoaded = false;
      if (shouldApplyClone({ isOpen, cloningAsset, appliedCloningAsset })) applyCloningAsset();
      appliedDialogRequestVersion = dialogRequestVersion;
    }
    wasOpen = isOpen;
  }
  $: product = jdbcProduct(formData.dbType);
  const databaseTypes = [
    { value: 'mysql', label: 'MySQL', port: '3306' },
    { value: 'postgresql', label: 'PostgreSQL', port: '5432' },
    { value: 'sqlite', label: 'SQLite', port: '0' },
    { value: 'oracle', label: 'Oracle', port: '1521' },
    { value: 'sqlserver', label: 'SQL Server', port: '1433' },
    { value: 'dm', label: '达梦 DM', port: '5236' },
    { value: 'kingbase', label: '人大金仓 Kingbase', port: '54321' },
    { value: 'opengauss', label: 'openGauss', port: '5432' },
    ...jdbcProducts,
    { value: 'redis', label: 'Redis', port: '6379' },
    { value: 'keydb', label: 'KeyDB', port: '6379' },
    { value: 'valkey', label: 'Valkey', port: '6379' },
    { value: 'mongodb', label: 'MongoDB', port: '27017' },
    { value: 'elasticsearch', label: 'Elasticsearch', port: '9200' },
    { value: 'opensearch', label: 'OpenSearch', port: '9200' },
    { value: 'memcached', label: 'Memcached', port: '11211' },
    { value: 'cassandra', label: 'Cassandra / ScyllaDB', port: '9042' },
    { value: 'couchbase', label: 'Couchbase', port: '8091' },
    { value: 'influxdb', label: 'InfluxDB', port: '8086' },
    { value: 'neo4j', label: 'Neo4j', port: '7687' },
    { value: 'kafka', label: 'Kafka', port: '9092' },
    { value: 'rocketmq', label: 'Apache RocketMQ', port: '9876' },
    { value: 'rabbitmq', label: 'RabbitMQ', port: '5672' }
  ];
  $: databaseTypeGroups = groupDatabaseTypesByCategory(databaseTypes);

  // Group selector state
  let showGroupDropdown = false;
  let groupSearchTerm = '';
  let selectedGroupIndex = -1;
  let jdbcDrivers = [];
  let jdbcDriversLoaded = false;

  let formData = createBlankConnectionFormData();

  // Extract all unique groups from existing assets
  $: allGroups = $assetsStore.reduce((groups, asset) => {
    if (asset.group && !groups.includes(asset.group)) {
      groups.push(asset.group);
    }
    return groups;
  }, []);

  // Filter groups based on search term
  $: filteredGroups = allGroups.filter(group =>
    group.toLowerCase().includes(groupSearchTerm.toLowerCase())
  );

  // Add custom input as an option if it doesn't match existing groups
  $: availableGroups = formData.group && !filteredGroups.includes(formData.group)
    ? [...filteredGroups, formData.group]
    : filteredGroups;
  $: isH2 = assetType === 'database' && formData.dbType === 'h2';
  $: embeddedH2 = isH2 && /^(?:jdbc:h2:)?(?:mem|file):/.test(formData.database.trim());
  $: isMongo = assetType === 'database' && formData.dbType === 'mongodb';
  $: localDatabase = assetType === 'database' && isFileDatabase(formData.dbType);
  $: isNativeDatabase = assetType === 'database' && isNativeDatabaseType(formData.dbType);
  $: supportsAuthNone = assetType === 'database' && databaseTypeSupportsAuthNone(formData.dbType);
  $: allowBlankPassword = assetType === 'database' && !!product && !localDatabase;
  $: requiresDatabaseUsername = !localDatabase && (authType !== 'none' || allowBlankPassword) && (!isNativeDatabase || databaseTypeRequiresUsername(formData.dbType));
  $: requiresDatabasePassword = !localDatabase && authType === 'password' && (
    assetType !== 'database' || databaseTypeRequiresPassword(formData.dbType)
  );
  $: showDatabasePasswordFields = authType === 'password' && !localDatabase && assetType !== 'tunnel';
  $: isDocker = assetType === 'docker';
  $: isTunnel = assetType === 'tunnel';
  $: showHostPortFields = !isTunnel && !localDatabase && !embeddedH2 && (!isDocker || dockerTransport === 'tcp');
  $: showDatabaseUsernameFieldForForm = showDatabaseUsernameField && assetType !== 'tunnel';
  $: showDatabaseUsernameField = !localDatabase && (
    assetType === 'ssh'
    || (assetType === 'database' && (authType !== 'none' || allowBlankPassword) && (requiresDatabaseUsername || supportsAuthNone))
  );
  $: selectedJDBCDriver = jdbcDrivers.find(driver => driver.id === jdbcDriverId(formData.dbType));
  $: jdbcProfiles = selectedJDBCDriver?.profiles || [];
  $: selectedJDBCProfile =
    jdbcProfiles.find(profile => profile.id === formData.driverProfileID) ||
    jdbcProfiles.find(profile => profile.version === selectedJDBCDriver?.recommendedVersion) ||
    jdbcProfiles[0] ||
    null;
  $: selectedJDBCProfileMissing = assetType === 'database' && !isNativeDatabase && selectedJDBCProfile && !selectedJDBCProfile.installed;
  $: isOracleDatabase = assetType === 'database' && formData.dbType === 'oracle';
  $: isSQLServerDatabase = assetType === 'database' && formData.dbType === 'sqlserver';

  function jdbcConnectionOptions() {
    return buildJDBCConnectionOptions(
      formData.dbType,
      formData.database,
      formData.oracleConnectionMode,
      formData.sqlServerInstanceName
    );
  }

  function parseDockerExtraMetadata(metadata = {}) {
    const extra = {};
    if (metadata.socket_path) extra.socketPath = metadata.socket_path;
    if (metadata.remote_socket) extra.remoteSocket = metadata.remote_socket;
    if (metadata.cli_fallback === 'false') extra.cliFallback = false;
    else if (metadata.cli_fallback === 'true') extra.cliFallback = true;
    if (metadata.tls === 'true') extra.tls = true;
    else if (metadata.tls === 'false') extra.tls = false;
    return extra;
  }

  function dockerMetadata() {
    return buildDockerMetadata({
      transport: dockerTransport,
      sshConnectionId: dockerTransport === 'ssh' ? dockerSshConnectionId : undefined,
      ...(dockerTransport === 'local' ? { socketPath: dockerExtraMetadata.socketPath } : {}),
      ...(dockerTransport === 'ssh' ? { remoteSocket: dockerExtraMetadata.remoteSocket, cliFallback: dockerExtraMetadata.cliFallback } : {}),
      ...(dockerTransport === 'tcp' ? { tls: dockerExtraMetadata.tls } : {})
    });
  }

  function validateDockerForm() {
    if (dockerTransport === 'ssh' && !dockerSshConnectionId) {
      return '请选择 SSH 连接';
    }
    if (dockerTransport === 'tcp') {
      if (!formData.host) return '请填写主机地址';
      const port = parseInt(formData.port);
      if (!Number.isInteger(port) || port <= 0 || port > 65535) return '请填写有效端口';
    }
    return '';
  }

  function dockerConnectionConfig(id) {
    return {
      id,
      name: formData.name,
      host: dockerTransport === 'tcp' ? formData.host : '',
      port: dockerTransport === 'tcp' ? parseInt(formData.port) : 0,
      user: '',
      auth_type: 'none',
      key_path: '',
      tags: [formData.group || '默认分组'],
      type: 'docker',
      metadata: dockerMetadata()
    };
  }

  async function loadSSHConnections() {
    sshConnectionsLoaded = true;
    if (!window.wailsBindings || typeof window.wailsBindings.GetConnections !== 'function') {
      return;
    }
    try {
      const list = await window.wailsBindings.GetConnections();
      sshConnections = (list || []).filter((conn) => (conn.type || 'ssh') === 'ssh');
    } catch (error) {
      console.warn('Failed to load SSH connections:', error);
    }
  }

  function selectDockerTransport(transport) {
    dockerTransport = transport;
    testResult = '';
    if (transport === 'tcp' && !editingAsset && !formData.host) {
      formData.port = getDefaultPortFor('docker');
    }
  }

  $: tunnelServers = sshConnections.filter(conn => conn.id !== editingAsset?.id);

  function validateTunnelForm() {
    if (!formData.name?.trim()) return '请填写隧道名称';
    if (!tunnelServerId || !tunnelServers.some(server => server.id === tunnelServerId)) {
      return '请选择有效的 SSH 服务器，隧道不能关联自身';
    }
    return validateTunnelRules(tunnelRules);
  }

  async function handleTestConnection() {
    if (isTunnel) {
      tunnelError = validateTunnelForm();
      testResult = tunnelError ? '' : '配置检查成功，启动时将连接 SSH 服务器';
      return;
    }
    if (!window.wailsBindings) {
      testResult = 'Wails 绑定未加载';
      return;
    }

    if (isDocker) {
      const dockerError = validateDockerForm();
      if (dockerError) {
        testResult = dockerError;
        return;
      }
      if (typeof window.wailsBindings.TestDockerConnection !== 'function') {
        testResult = '当前版本不支持 Docker 连接测试';
        return;
      }
    } else if (localDatabase && !formData.database.trim()) {
      testResult = '请填写数据库文件路径或 :memory:';
      return;
    } else if (isH2 && !formData.database.trim()) {
      testResult = '请填写 H2 数据库名或路径';
      return;
    } else if (!localDatabase && !embeddedH2 && !formData.host) {
      testResult = '请填写主机地址';
      return;
    }

    if (selectedJDBCProfileMissing) {
	  testResult = `请先在全局设置中安装 ${selectedJDBCDriver.name} ${selectedJDBCProfile.version} JDBC 驱动`;
      return;
    }

    if (requiresDatabasePassword && !formData.password) {
      testResult = '请输入密码以测试连接';
      return;
    }

    if (requiresDatabaseUsername && !formData.username) {
      testResult = '请填写用户名';
      return;
    }


    if (authType === 'key' && !formData.keyPath) {
      testResult = '请选择 SSH 密钥文件';
      return;
    }

    testingConnection = true;
    testResult = '';

    try {
      if (isDocker) {
        await window.wailsBindings.TestDockerConnection(dockerConnectionConfig(formData.id || ''));
      } else if (assetType === 'database' && isNativeDatabase) {
        await window.wailsBindings.TestNativeDatabaseConnection(
          formData.host,
          parseInt(formData.port),
          authType === 'none' ? '' : formData.username,
          authType === 'none' ? '' : formData.password,
          formData.dbType,
          isMongo ? formData.mongoAuthSource || 'admin' : formData.database
        );
      } else if (assetType === 'database') {
        const options = jdbcConnectionOptions();
        const testDatabaseConnection = window.wailsBindings.TestDatabaseConnectionWithOptions || window.wailsBindings.TestDatabaseConnection;
        await testDatabaseConnection(
          localDatabase || embeddedH2 ? '' : formData.host,
          localDatabase || embeddedH2 ? 0 : parseInt(formData.port),
          localDatabase ? '' : formData.username,
          localDatabase || authType === 'none' ? '' : formData.password,
          formData.dbType,
          options.database,
          { ...options.properties, driverProfileID: formData.driverProfileID || '' }
        );
      } else {
        const authValue = authType === 'key' ? formData.keyPath : formData.password;
        const args = [
          formData.host,
          parseInt(formData.port),
          formData.username,
          authType,
          authValue,
          formData.passphrase || ''
        ];
        if (assetType === 'ssh' && jumpId) {
          await window.wailsBindings.TestSSHRoute(...args, jumpId, jumpSecrets);
        } else {
          await window.wailsBindings.TestConnection(...args);
        }
      }
      testResult = '✓ 连接成功';
    } catch (error) {
      console.error('Connection test failed:', error);
      testResult = '✗ 连接失败: ' + error;
    } finally {
      testingConnection = false;
    }
  }

  async function handleSelectKeyFile() {
    if (!window.wailsBindings) {
      alert('Wails 绑定未加载');
      return;
    }

    try {
      const filePath = await window.wailsBindings.SelectSSHKeyFile();
      if (filePath) {
        formData.keyPath = filePath;
      }
    } catch (error) {
      console.error('Failed to select key file:', error);
      testResult = '选择密钥文件失败: ' + error;
    }
  }

  async function handleSubmit() {
    if (assetType === 'ssh' && jumpId && !selectedJump) {
      testResult = '✗ 跳板机不可用，请重新选择';
      return;
    }
    if (!window.wailsBindings) {
      alert('Wails 绑定未加载');
      return;
    }

    if (isDocker) {
      if (!formData.name) {
        alert('请填写连接名称');
        return;
      }
      const dockerError = validateDockerForm();
      if (dockerError) {
        alert(dockerError);
        return;
      }
    } else if (isTunnel) {
      tunnelError = validateTunnelForm();
      if (tunnelError) return;
    } else if (!formData.name || (showHostPortFields && !formData.host)) {
      alert('请填写必填字段（连接名称、主机地址）');
      return;
    }

    if (isH2 && !formData.database.trim()) {
      alert('请填写 H2 数据库名或路径');
      return;
    }
    if (localDatabase && !formData.database.trim()) {
      alert('请填写数据库文件路径或 :memory:');
      return;
    }

    if (selectedJDBCProfileMissing) {
	  alert(`请先在全局设置中安装 ${selectedJDBCDriver.name} ${selectedJDBCProfile.version} JDBC 驱动`);
      return;
    }

    if (requiresDatabaseUsername && !formData.username) {
      alert('请填写用户名');
      return;
    }

    if (requiresDatabasePassword && !formData.password) {
      alert('请输入密码');
      return;
    }

    if (authType === 'key' && !formData.keyPath) {
      alert('密钥认证需要选择密钥文件');
      return;
    }

    savingConnection = true;

    try {
      const isEdit = !!editingAsset?.id;
      const connectionId = isEdit ? editingAsset.id : `conn_${Date.now()}`;
      if (assetType === 'tunnel') {
        const tunnelData = {
          id: connectionId,
          name: formData.name,
          host: '',
          port: 0,
          user: '',
          auth_type: 'none',
          tags: [formData.group || '默认分组'],
          type: 'tunnel',
          metadata: {
            domain: 'tunnel',
            server_connection_id: tunnelServerId
          },
          tunnel_rules: buildTunnelRulesPayload(tunnelRules)
        };
        if (isEdit) {
          await window.wailsBindings.UpdateConnection(tunnelData);
          await onUpdate(tunnelData);
        } else {
          await onAdd(tunnelData);
        }
        editingAsset = null;
        isOpen = false;
        return;
      }

      const connectionData = isDocker ? dockerConnectionConfig(connectionId) : {
        id: connectionId,
        name: formData.name,
        host: localDatabase || embeddedH2 ? '' : formData.host,
        port: localDatabase || embeddedH2 ? 0 : parseInt(formData.port),
        user: localDatabase || (isNativeDatabase && authType === 'none') ? '' : formData.username,
        auth_type: authType,
        key_path: authType === 'key' ? formData.keyPath : '',
        tags: [formData.group || '默认分组'],
        type: assetType,
        metadata: {
          database: assetType === 'database' ? (formData.database || undefined) : undefined,
          db_type: assetType === 'database' ? formData.dbType : undefined,
          driver_profile_id: assetType === 'database' ? (formData.driverProfileID || undefined) : undefined,
          mongo_auth_source: isMongo ? formData.mongoAuthSource?.trim() || 'admin' : undefined,
          oracle_connection_mode: assetType === 'database' && formData.dbType === 'oracle' ? formData.oracleConnectionMode : undefined,
          sqlserver_instance_name: assetType === 'database' && formData.dbType === 'sqlserver' ? formData.sqlServerInstanceName || undefined : undefined,
          domain: resolveAssetDomain({ type: assetType, metadata: assetType === 'database' ? { db_type: formData.dbType } : {} }),
          auto_reconnect: assetType === 'ssh' && autoReconnect ? 'true' : undefined,
          jump_connection_id: assetType === 'ssh' ? jumpId || undefined : undefined,
          encoding: assetType === 'ssh' ? normalizeTerminalCharset(formData.encoding) : undefined
        }
      };

      if (isEdit) {
        // Update existing connection
        await window.wailsBindings.UpdateConnection(connectionData);

        // Save password if checkbox is checked
        if (!localDatabase && authType === 'password' && formData.password && formData.savePassword) {
          await window.wailsBindings.SavePassword(connectionData.id, formData.password);
        } else if (localDatabase || authType === 'none' || (authType === 'password' && !formData.savePassword)) {
          // 无认证或未勾选保存时清理已存密码
          await window.wailsBindings.DeletePassword(connectionData.id);
        }

        onUpdate(connectionData);
      } else {
        // Add new connection
        onAdd(connectionData);

        // Save password if checkbox is checked
        if (!localDatabase && authType === 'password' && formData.password && formData.savePassword) {
          await window.wailsBindings.SavePassword(connectionData.id, formData.password);
        }
      }

      editingAsset = null;
      isOpen = false;
    } catch (error) {
      console.error('Failed to save connection:', error);
      alert('保存连接失败: ' + error);
    } finally {
      savingConnection = false;
    }
  }

  function resetForm() {
    jumpId = '';
    jumpSecrets = {};
    autoReconnect = false;
    assetType = 'ssh';
    authType = 'password';
    dockerTransport = 'local';
    dockerSshConnectionId = '';
    dockerExtraMetadata = {};
    tunnelRules = [newTunnelRule('local')];
    tunnelServerId = '';
    tunnelError = '';
    formData = createBlankConnectionFormData();
    testResult = '';
    showPassword = false;
    showPassphrase = false;
    showGroupDropdown = false;
    groupSearchTerm = '';
    selectedGroupIndex = -1;
    jdbcDriversLoaded = false;
    editingAssetLoaded = false; // Reset the loaded flag
    resetEditingAssetId = null;
    // 编辑时由 GetConnection 回填类型，不能在响应式更新末尾先写入侧栏的默认类型。
    // 否则回填相同类型时不会触发服务器列表加载和主机字段显隐。
    if (!editingAsset) {
      applyPreferredDomainDefaults();
      applyOpenDefaults();
    }
    formData = applyPreferredGroupToFormData(formData, preferredGroup);
    groupSearchTerm = formData.group || '';
  }

  // 支持从外部（如 SSH 资产菜单）预置 Docker 接入方式与关联 SSH 连接。
  function applyOpenDefaults() {
    if (!defaults) return;
    if (defaults.assetType) {
      assetType = defaults.assetType;
      formData.port = getDefaultPortFor(assetType, formData.dbType);
    }
    if (assetType === 'docker') {
      if (['local', 'ssh', 'tcp'].includes(defaults.transport)) {
        dockerTransport = defaults.transport;
      }
      if (defaults.sshConnectionId) {
        dockerSshConnectionId = defaults.sshConnectionId;
      }
    }
    if (defaults.name) {
      formData.name = defaults.name;
    }
  }

  function applyPreferredDomainDefaults() {
    const defaults = defaultAssetTypeForDomain(preferredDomain);
    assetType = defaults.assetType || 'ssh';
    if (defaults.dbType) {
      formData.dbType = defaults.dbType;
    }
    formData.port = getDefaultPortFor(assetType, formData.dbType);
  }

  function applyCloningAsset() {
    if (!cloningAsset) return;
    formData = { ...createBlankConnectionFormData(), ...cloningAsset, id: '', passphrase: '' };
    jumpId = cloningAsset.metadata?.jump_connection_id || '';
    jumpSecrets = {};
    autoReconnect = cloningAsset.metadata?.auto_reconnect === 'true';
    assetType = cloningAsset.type || 'ssh';
    authType = cloningAsset.authType || 'password';
    if (assetType === 'docker') {
      const metadata = cloningAsset.metadata || {};
      dockerTransport = metadata.transport || 'local';
      dockerSshConnectionId = metadata.ssh_connection_id || '';
      dockerExtraMetadata = parseDockerExtraMetadata(metadata);
    }
    groupSearchTerm = formData.group;
    testResult = '';
    appliedCloningAsset = cloningAsset;
  }

  $: if (
    isOpen
    && !editingAsset
    && !cloningAsset
    && appliedPreferredGroupVersion !== dialogRequestVersion
  ) {
    formData = applyPreferredGroupToFormData(formData, preferredGroup);
    groupSearchTerm = resolvePreferredConnectionGroup(preferredGroup) || formData.group || '';
    appliedPreferredGroupVersion = dialogRequestVersion;
  }

  function getDefaultPortFor(type, dbType) {
    switch (type) {
      case 'ssh': return '22';
      case 'docker': return '2375';
      case 'database':
        return databaseTypes.find(type => type.value === dbType)?.port || '';
      default: return '';
    }
  }

  $: if (formData.port === '') {
    formData.port = getDefaultPort();
  }

  function getDefaultPort() {
    return getDefaultPortFor(assetType, formData.dbType);
  }

  function selectAssetType(type) {
    assetType = type;
    testResult = '';
    if (!editingAsset) {
      formData.port = getDefaultPortFor(type, formData.dbType);
    }
  }

  async function selectDatabaseFile() {
    try {
      const path = await window.wailsBindings.SelectDatabaseFile();
      if (path) formData.database = isH2 ? 'file:' + path.replace(/\.mv\.db$/, '') : path;
      testResult = '';
    } catch (error) {
      testResult = error?.message || String(error);
    }
  }

  function selectDatabaseType(databaseType) {
    browsingTypes = false;
    if (databaseType === formData.dbType) return;
    if (isFileDatabase(databaseType) || isFileDatabase(formData.dbType) || ['h2','mongodb'].includes(databaseType) || isH2 || isMongo) formData.database = '';
    if (isH2 || isMongo || databaseType === 'h2' || databaseType === 'mongodb') {
      formData.username = databaseType === 'h2' ? 'sa' : '';
      formData.password = '';
      formData.savePassword = false;
    }
    if (isFileDatabase(databaseType)) {
      formData.username = '';
      formData.password = '';
      formData.savePassword = false;
    }
    formData.dbType = databaseType;
    const driver = jdbcDrivers.find(item => item.id === jdbcDriverId(databaseType));
    formData.driverProfileID = isNativeDatabaseType(databaseType)
      ? ''
      : (driver?.profiles?.find(profile => profile.version === driver.recommendedVersion)?.id || driver?.profiles?.[0]?.id || '');
    formData.port = getDefaultPortFor('database', databaseType);
    if (databaseType === 'mongodb') formData.mongoAuthSource = 'admin';
    if (databaseType === 'h2') {
      authType = 'none';
    } else if (databaseType === 'redis' || databaseType === 'elasticsearch') {
      authType = 'password';
    } else if (databaseTypeSupportsAuthNone(databaseType)) {
      if (!editingAsset) {
        authType = 'none';
      } else if (authType !== 'none' && authType !== 'password') {
        authType = 'none';
      }
    } else {
      authType = 'password';
    }
    testResult = '';
  }

  $: if (assetType === 'ssh') {
    if (authType !== 'password' && authType !== 'key') {
      authType = 'password';
    }
  } else if (assetType === 'docker') {
    // Docker 不使用用户名/密码，认证由接入方式（本机 / SSH 连接 / TCP）决定
    authType = 'none';
  } else if (assetType === 'tunnel') {
    // 隧道复用所选 SSH 服务器的认证信息，自身不需要密码
    authType = 'none';
  } else if (assetType === 'database' && formData.dbType === 'memcached') {
    authType = 'none';
  } else if (supportsAuthNone || allowBlankPassword) {
    if (authType !== 'none' && authType !== 'password') {
      authType = 'none';
    }
  } else if (authType !== 'password') {
    // 数据库和 Docker 默认密码认证；Kafka 等支持「无」时走上一分支
    authType = 'password';
  }

  // Load connection data when editing
  function applyTunnelAsset(asset) {
    const serverId = asset?.metadata?.server_connection_id;
    tunnelServerId = serverId && serverId !== asset.id ? serverId : '';
    tunnelRules = tunnelRulesFromAsset(asset);
    if (tunnelRules.length === 0) tunnelRules = [newTunnelRule('local')];
    tunnelError = '';
  }

  async function loadConnectionData() {
    if (!shouldLoadEditConnection({ isOpen, targetId: editingAsset?.id, loaded: editingAssetLoaded })) return;
    const requestedId = editingAsset.id;

    try {
      const conn = await window.wailsBindings.GetConnection(requestedId);
      if (conn && shouldApplyEditConnectionResult({ isOpen, requestedId, activeId: editingAsset?.id })) {
        formData = {
          id: conn.id,
          name: conn.name || '',
          host: conn.host || '',
          port: conn.port?.toString() || '',
          username: conn.user || '',
          password: '', // Will load separately
          savePassword: false, // Will check separately
          keyPath: conn.key_path || '',
          passphrase: '',
          group: conn.tags?.[0] || '',
          dbType: conn.metadata?.db_type || 'mysql',
		  driverProfileID: conn.metadata?.driver_profile_id || '',
          database: conn.metadata?.database || '',
          mongoAuthSource: conn.metadata?.mongo_auth_source || 'admin',
          oracleConnectionMode: conn.metadata?.oracle_connection_mode === 'sid' ? 'sid' : 'service',
          sqlServerInstanceName: conn.metadata?.sqlserver_instance_name || '',
          encoding: conn.metadata?.encoding || 'utf-8',
        };
        groupSearchTerm = formData.group;
        jumpId = conn.metadata?.jump_connection_id || '';
        jumpSecrets = {};
        autoReconnect = conn.metadata?.auto_reconnect === 'true';
        assetType = conn.type || 'ssh';
        authType = conn.auth_type || 'password';
        if (assetType === 'docker') {
          dockerTransport = conn.metadata?.transport || 'local';
          dockerSshConnectionId = conn.metadata?.ssh_connection_id || '';
          dockerExtraMetadata = parseDockerExtraMetadata(conn.metadata || {});
        }
        if (assetType === 'tunnel') {
          applyTunnelAsset(conn);
        }
        editingAssetLoaded = true; // Mark as loaded

        // Load password if saved
        try {
          const hasPassword = !isFileDatabase(conn.metadata?.db_type) && conn.auth_type !== 'none' && await window.wailsBindings.HasPassword(conn.id);
          if (hasPassword && shouldApplyEditConnectionResult({ isOpen, requestedId, activeId: editingAsset?.id })) {
            formData.savePassword = true;
            const password = await window.wailsBindings.GetPassword(conn.id);
            if (shouldApplyEditConnectionResult({ isOpen, requestedId, activeId: editingAsset?.id })) {
              formData.password = password || '';
            }
          }
        } catch (error) {
          console.warn('Failed to load password:', error);
        }
      }
    } catch (error) {
      console.error('Failed to load connection:', error);
    }
  }

  $: if (isOpen && editingAsset) {
    loadConnectionData();
  }

  $: if (isOpen && (assetType === 'ssh' || assetType === 'tunnel' || (assetType === 'docker' && dockerTransport === 'ssh')) && !sshConnectionsLoaded) {
    loadSSHConnections();
  }

  $: if (!isOpen) {
    sshConnectionsLoaded = false;
  }

  $: if (isOpen && assetType === 'database' && !isNativeDatabase && !jdbcDriversLoaded) {
    loadJDBCDrivers();
  }

  // 编辑对象切换后强制清空旧表单，并为新对象重新加载。
  $: if (editingAsset && formData.id !== editingAsset.id && resetEditingAssetId !== editingAsset.id) {
    resetForm();
    resetEditingAssetId = editingAsset.id;
    editingAssetLoaded = false;
    // 在同一轮状态更新中启动新目标加载，避免首次点击只显示空白表单。
    loadConnectionData();
  }

  // Group selector handlers
  function toggleGroupDropdown() {
    showGroupDropdown = !showGroupDropdown;
    if (showGroupDropdown) {
      groupSearchTerm = formData.group || '';
      // Find index of selected group
      selectedGroupIndex = availableGroups.indexOf(formData.group);
    }
  }

  function handleGroupSearchInput(e) {
    groupSearchTerm = e.target.value;
    formData.group = e.target.value;
    showGroupDropdown = true;
    selectedGroupIndex = -1;
    editingAssetLoaded = false; // Reset the loaded flag
  }

  function selectGroup(group) {
    formData.group = group;
    groupSearchTerm = group;
    showGroupDropdown = false;
    selectedGroupIndex = availableGroups.indexOf(group);
  }

  function handleGroupKeydown(e) {
    const groups = availableGroups;
    if (!showGroupDropdown) {
      if (e.key === 'ArrowDown' || e.key === 'ArrowUp' || e.key === 'Enter') {
        e.preventDefault();
        showGroupDropdown = true;
        groupSearchTerm = formData.group || '';
        selectedGroupIndex = groups.indexOf(formData.group);
      }
      return;
    }

    switch (e.key) {
      case 'ArrowDown':
        e.preventDefault();
        selectedGroupIndex = Math.min(selectedGroupIndex + 1, groups.length - 1);
        break;
      case 'ArrowUp':
        e.preventDefault();
        selectedGroupIndex = Math.max(selectedGroupIndex - 1, 0);
        break;
      case 'Enter':
        e.preventDefault();
        if (selectedGroupIndex >= 0 && selectedGroupIndex < groups.length) {
          selectGroup(groups[selectedGroupIndex]);
        } else {
          showGroupDropdown = false;
        }
        break;
      case 'Escape':
        e.preventDefault();
        showGroupDropdown = false;
        groupSearchTerm = formData.group || '';
        break;
      case 'Tab':
        e.preventDefault();
        showGroupDropdown = false;
        break;
    }
  }

  // Close dropdown when clicking outside
  function handleGroupBlur() {
    setTimeout(() => {
      showGroupDropdown = false;
    }, 150);
  }

  async function loadJDBCDrivers() {
    if (!window.wailsBindings || typeof window.wailsBindings.ListJDBCDrivers !== 'function') {
      return;
    }
    try {
      jdbcDrivers = await window.wailsBindings.ListJDBCDrivers();
	  if (!formData.driverProfileID) {
		const driver = jdbcDrivers.find(item => item.id === jdbcDriverId(formData.dbType));
		formData.driverProfileID = driver?.profiles?.find(profile => profile.version === driver.recommendedVersion)?.id || driver?.profiles?.[0]?.id || '';
	  }
      jdbcDriversLoaded = true;
    } catch (error) {
      console.warn('Failed to load JDBC driver status:', error);
      jdbcDriversLoaded = true;
    }
  }
</script>

<Dialog
   bind:isOpen={isOpen}
   onClose={() => {
     if (browsingTypes) browsingTypes = false;
     else isOpen = false;
   }}
   title={browsingTypes ? '选择数据库类型' : editingAsset ? "编辑连接" : "添加连接"}
   size={browsingTypes ? 'lg' : 'md'}
  >
   {#if browsingTypes}
     <DatabaseTypePicker groups={databaseTypeGroups} selected={formData.dbType} drivers={jdbcDrivers} onSelect={selectDatabaseType} onCancel={() => browsingTypes = false} />
   {:else}
   <div class="mb-4">
    <div class="block text-xs font-medium ops-field-label mb-2">连接类型</div>
    <div class="grid grid-cols-4 gap-2">
      <button
        type="button"
        on:click={() => selectAssetType('ssh')}
        class={choiceClass(assetType === 'ssh')}
      >
        <div class="flex items-center justify-center gap-1">
          <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M5 12h14M5 12a2 2 0 01-2-2V6a2 2 0 012-2h14a2 2 0 012 2v4a2 2 0 01-2 2M5 12a2 2 0 00-2 2v4a2 2 0 002 2h14a2 2 0 002-2v-4a2 2 0 00-2-2m-2-4h.01M17 16h.01" />
          </svg>
          <span class="text-xs font-medium">SSH</span>
        </div>
      </button>

      <button
        type="button"
        on:click={() => selectAssetType('database')}
        class={choiceClass(assetType === 'database')}
      >
        <div class="flex items-center justify-center gap-1">
          <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 7v10c0 2.21 3.582 4 8 4s8-1.79 8-4V7M4 7c0 2.21 3.582 4 8 4s8-1.79 8-4M4 7c0-2.21 3.582-4 8-4s8 1.79 8 4m0 5c0 2.21-3.582 4-8 4s-8-1.79-8-4" />
          </svg>
          <span class="text-xs font-medium">数据库</span>
        </div>
      </button>

      <button
        type="button"
        on:click={() => selectAssetType('tunnel')}
        class={choiceClass(assetType === 'tunnel')}
      >
        <div class="flex items-center justify-center gap-1">
          <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 9a2 2 0 012-2h2.6a2 2 0 011.6.8l.8 1.2H18a2 2 0 012 2v6a2 2 0 01-2 2H6a2 2 0 01-2-2V9zm5 3.5a1 1 0 102 0 1 1 0 00-2 0zm6 0a1 1 0 102 0 1 1 0 00-2 0zM11 13h3" />
          </svg>
          <span class="text-xs font-medium">隧道</span>
        </div>
      </button>

      <button
        type="button"
        on:click={() => selectAssetType('docker')}
        class={choiceClass(assetType === 'docker')}
      >
        <div class="flex items-center justify-center gap-1">
          <svg class="w-4 h-4" fill="currentColor" viewBox="0 0 24 24">
            <path d="M13.983 11.078h2.119a.186.186 0 00.186-.185V9.006a.186.186 0 00-.186-.186h-2.119a.185.185 0 00-.185.185v1.888c0 .102.083.185.185.185m-2.954-3.333h2.118a.186.186 0 00.186-.186V5.671a.186.186 0 00-.186-.185h-2.118a.185.185 0 00-.185.185v1.888c0 .102.082.185.185.185m-2.954 3.333h2.118a.186.186 0 00.186-.185V9.006a.186.186 0 00-.186-.186H8.075a.186.186 0 00-.186.186v1.888c0 .102.083.185.186.185m-2.954-3.333h2.119a.186.186 0 00.185-.186V5.671a.185.185 0 00-.185-.185H5.12a.186.186 0 00-.186.185v1.888c0 .102.084.185.186.185m-2.93 3.333h2.12a.185.185 0 00.185-.185V9.006a.185.185 0 00-.186-.186h-2.12a.185.185 0 00-.184.186v1.888c0 .102.083.185.185.185M20.69 6.662c.057.16.09.331.09.51v7.9c0 3.058-2.724 4.928-8.78 4.928-6.055 0-8.779-1.87-8.779-4.928v-7.9c0-.179.033-.35.09-.51C1.536 7.396 0 9.522 0 12.072v3.639c0 4.072 3.608 6.789 12 6.789 8.391 0 12-2.717 12-6.79v-3.638c0-2.55-1.536-4.677-4.31-6.41" />
          </svg>
          <span class="text-xs font-medium">Docker</span>
        </div>
      </button>
    </div>
   </div>

   <form on:submit|preventDefault={handleSubmit} on:input={() => { if (isTunnel) tunnelError = testResult = ''; }} class="space-y-3">
      <div>
       <label class={labelClass} for="connection-name">
         连接名称 <span class="ops-required">*</span>
       </label>
       <input
         type="text"
         id="connection-name"
         required
         bind:value={formData.name}
         placeholder="例如：生产服务器-01"
         class={inputClass}
       />
     </div>

     {#if assetType === 'tunnel'}
       <div>
         <label class={labelClass} for="tunnel-server">
           SSH 服务器 <span class="ops-required">*</span>
         </label>
         <select id="tunnel-server" bind:value={tunnelServerId} on:change={() => { tunnelError = testResult = ''; }} class={inputClass}>
           <option value="">请选择服务器</option>
           {#each tunnelServers as conn (conn.id)}
             <option value={conn.id}>{conn.name} · {conn.username || conn.user}@{conn.host}:{conn.port}</option>
           {/each}
         </select>
         {#if sshConnectionsLoaded && tunnelServers.length === 0}
           <p class="mt-1 text-[10px] ops-help">暂无已保存的 SSH 服务器，请先添加 SSH 连接。</p>
         {/if}
         <p class="mt-1 text-[10px] ops-help">隧道会自行建立后台 SSH 连接，不需要打开终端。</p>
       </div>
       <div>
         <div class="flex items-center justify-between">
           <div class={labelClass}>转发规则 <span class="ops-required">*</span></div>
           <button
             type="button"
             class="ops-icon-button px-2 py-1 rounded-md text-[11px]"
             on:click={() => tunnelRules = [...tunnelRules, newTunnelRule('local')]}
           >新增规则</button>
         </div>
         {#each tunnelRules as rule, index (rule.id)}
           <div class="mb-2 p-2 rounded-lg border" style="border-color: var(--border-primary);">
             <div class="flex items-center justify-between mb-1.5">
               <span class="text-[11px] font-medium">规则 {index + 1}</span>
               <button
                 type="button"
                 class="ops-icon-button px-2 py-0.5 rounded-md text-[11px] disabled:opacity-40"
                 disabled={tunnelRules.length <= 1}
                 on:click={() => tunnelRules = tunnelRules.filter((item) => item.id !== rule.id)}
               >删除</button>
             </div>
             <div class="grid grid-cols-3 gap-2 mb-1.5">
               <div>
                 <label class="block text-[10px] ops-field-label mb-0.5">类型</label>
                 <select class="w-full px-2 py-1 ops-input border rounded-md text-xs" bind:value={rule.kind}
                   on:change={() => { rule.target_host = rule.kind === 'socks5' ? '' : (rule.target_host || '127.0.0.1'); }}>
                   {#each TUNNEL_RULE_KINDS as kind (kind.id)}
                     <option value={kind.id}>{kind.label}</option>
                   {/each}
                 </select>
               </div>
               <div class="col-span-2">
                 <label class="block text-[10px] ops-field-label mb-0.5">规则名称</label>
                 <input type="text" class="w-full px-2 py-1 ops-input border rounded-md text-xs" bind:value={rule.name} placeholder="例如：数据库" />
               </div>
             </div>
             <div class="grid grid-cols-2 gap-2">
               <div>
                 <label class="block text-[10px] ops-field-label mb-0.5">{rule.kind === 'remote' ? '远端监听地址' : '本地监听地址'}</label>
                 <input type="text" class="w-full px-2 py-1 ops-input border rounded-md text-xs" bind:value={rule.listen_host} placeholder="127.0.0.1" />
               </div>
               <div>
                 <label class="block text-[10px] ops-field-label mb-0.5">{rule.kind === 'remote' ? '远端端口' : '本地端口'}</label>
                 <input type="number" min="1" max="65535" class="w-full px-2 py-1 ops-input border rounded-md text-xs" bind:value={rule.listen_port} placeholder="13306" />
               </div>
               {#if ruleNeedsTarget(rule.kind)}
                 <div>
                   <label class="block text-[10px] ops-field-label mb-0.5">{rule.kind === 'remote' ? '本机目标地址' : '服务器可访问的目标'}</label>
                   <input type="text" class="w-full px-2 py-1 ops-input border rounded-md text-xs" bind:value={rule.target_host} placeholder="127.0.0.1" />
                 </div>
                 <div>
                   <label class="block text-[10px] ops-field-label mb-0.5">目标端口</label>
                   <input type="number" min="1" max="65535" class="w-full px-2 py-1 ops-input border rounded-md text-xs" bind:value={rule.target_port} placeholder="3306" />
                 </div>
               {:else}
                 <p class="col-span-2 text-[10px] ops-help">SOCKS5 由客户端在连接时指定目标，无需填写目标地址。</p>
               {/if}
             </div>
           </div>
         {/each}
         {#if tunnelError}<p class="mt-1 text-[11px]" role="alert" style="color: var(--danger, #ef4444);">{tunnelError}</p>{/if}
       </div>
     {/if}

     {#if assetType === 'docker'}
       <div>
         <div class={labelClass}>接入方式</div>
         <div class="flex gap-2">
           {#each dockerTransportOptions as option (option.value)}
             <button
               type="button"
               on:click={() => selectDockerTransport(option.value)}
               class={authChoiceClass(dockerTransport === option.value)}
             >
               <div class="text-xs font-medium">{option.label}</div>
             </button>
           {/each}
         </div>
         <p class="mt-0.5 text-[10px] ops-help">
           {dockerTransportOptions.find((option) => option.value === dockerTransport)?.help}
         </p>
       </div>

       {#if dockerTransport === 'ssh'}
         <div>
           <label class={labelClass} for="docker-ssh-connection">
             SSH 连接 <span class="ops-required">*</span>
           </label>
           <select
             id="docker-ssh-connection"
             bind:value={dockerSshConnectionId}
             on:change={() => { testResult = ''; }}
             class={inputClass}
           >
             <option value="">请选择 SSH 连接</option>
             {#each sshConnections as conn (conn.id)}
               <option value={conn.id}>{conn.name}{conn.host ? ` (${conn.host})` : ''}</option>
             {/each}
           </select>
           {#if sshConnectionsLoaded && sshConnections.length === 0}
             <p class="mt-0.5 text-[10px] ops-help">暂无已保存的 SSH 连接，请先添加 SSH 资产。</p>
           {/if}
         </div>
       {/if}
     {/if}

     {#if assetType === 'ssh'}
       <div>
         <label for="ssh-jump" class={labelClass}>跳板机</label>
         <select id="ssh-jump" class={inputClass} bind:value={jumpId} on:change={() => { jumpSecrets = {}; testResult = ''; }}>
           <option value="">直接连接</option>
           {#if jumpId && !selectedJump}
             <option value={jumpId} disabled>原跳板机不可用，请重新选择</option>
           {/if}
           {#each jumpOptions as conn (conn.id)}
             <option value={conn.id}>{conn.name} · {conn.user}@{conn.host}:{conn.port}</option>
           {/each}
         </select>
         {#if selectedJump}
           <p class="mt-2 text-xs ops-help break-all">{jumpSteps.map(c => c.name).concat(formData.host || '目标机').join(' → ')}</p>
           {#each jumpSteps as step, index (step.id)}
             <label for={'ssh-jump-secret-' + index} class="block mt-2 mb-1 text-xs ops-field-label">
               {step.name} · {step.auth_type === 'key' ? '密钥口令' : '密码'}（仅测试时使用）
             </label>
             <input id={'ssh-jump-secret-' + index} type="password" autocomplete="off" class={inputClass} bind:value={jumpSecrets[step.id]}
               placeholder={step.auth_type === 'key' ? '未加密的私钥可留空' : '留空使用跳板机已保存的密码'} />
           {/each}
         {/if}
         <label class="flex items-center gap-2 mt-3 text-xs ops-field-label">
           <input id="ssh-auto-reconnect" type="checkbox" bind:checked={autoReconnect} class="accent-control" />
           断线自动重连
         </label>
         {#if autoReconnect}
           <p class="mt-1 text-xs ops-help">仅在当前会话内复用认证信息，最多重试 5 次。重连后打开新的 Shell，不重发命令。</p>
         {/if}
       </div>
       <div>
         <div class={labelClass}>
           认证方式
         </div>
         <div class="flex gap-2">
           <button
             type="button"
             on:click={() => { authType = 'password'; testResult = ''; }}
             class={authChoiceClass(authType === 'password')}
           >
             <div class="text-xs font-medium">密码</div>
           </button>
           <button
             type="button"
             on:click={() => { authType = 'key'; testResult = ''; }}
             class={authChoiceClass(authType === 'key')}
           >
             <div class="text-xs font-medium">SSH 密钥</div>
           </button>
         </div>
       </div>
     {/if}
      {#if authType === 'key'}
        <div>
          <label class={labelClass} for="ssh-key-path">
            SSH 私钥文件
          </label>
          <div class="flex gap-1.5">
            <input
              type="text"
              id="ssh-key-path"
              bind:value={formData.keyPath}
              placeholder="点击选择密钥文件 (例如: ~/.ssh/id_rsa)"
              readonly
              class="flex-1 px-3 py-1.5 ops-input ops-input-readonly border rounded-md text-xs focus:outline-none transition-all"
            />
            <button
              type="button"
              on:click={handleSelectKeyFile}
              class="px-3 py-1.5 accent-gradient rounded-md text-xs font-medium transition-all whitespace-nowrap"
            >
              选择文件
            </button>
          </div>
        </div>

        <div>
          <label class={labelClass} for="ssh-key-passphrase">
            Passphrase（可选）
          </label>
          <div class="relative">
            {#if showPassphrase}
              <input
                type="text"
                id="ssh-key-passphrase"
                bind:value={formData.passphrase}
                placeholder="如果密钥已加密，请输入 passphrase"
                class={passwordInputClass}
              />
            {:else}
              <input
                type="password"
                id="ssh-key-passphrase"
                bind:value={formData.passphrase}
                placeholder="如果密钥已加密，请输入 passphrase"
                class={passwordInputClass}
              />
            {/if}
            <button
              type="button"
              on:click={() => showPassphrase = !showPassphrase}
              class="absolute right-2 top-1/2 transform -translate-y-1/2 p-1 ops-icon-inline rounded transition-colors"
            >
              {#if showPassphrase}
                <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                  <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M15 12a3 3 0 11-6 0 3 3 0 016 0z" />
                  <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M2.458 12C3.732 7.943 7.523 5 12 5c4.478 0 8.268 2.943 9.542 7-1.274 4.057-5.064 7-9.542 7-4.477 0-8.268-2.943-9.542-7z" />
                </svg>
              {:else}
                <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                  <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M13.875 18.825A10.05 10.05 0 0112 19c-4.478 0-8.268-2.943-9.543-7a9.97 9.97 0 011.563-3.029m5.858.908a3 3 0 114.243 4.243M9.878 9.878l4.242 4.242M9.88 9.88l-3.29-3.29m7.532 7.532l3.29 3.29M3 3l3.59 3.59m0 0A9.953 9.953 0 0112 5c4.478 0 8.268 2.943 9.543 7a10.025 10.025 0 01-4.132 5.411m0 0L21 21" />
                </svg>
              {/if}
            </button>
          </div>
          <p class="mt-0.5 text-[10px] ops-help">
            如果您的 SSH 密钥文件已加密，请输入 passphrase。否则留空即可。
          </p>
        </div>
      {/if}

     {#if assetType === 'ssh'}
       <div>
         <label class={labelClass} for="connection-encoding">编码</label>
         <select id="connection-encoding" bind:value={formData.encoding} class={inputClass}>
           {#each TERMINAL_CHARSET_OPTIONS as option}
             <option value={option.id}>{option.label}</option>
           {/each}
         </select>
         <p class="mt-0.5 text-[10px] ops-help">远端终端为 GBK 等中文编码时请改这里，否则粘贴中文会乱码。已打开的会话会立即生效。</p>
       </div>
     {/if}

     {#if testResult}
       <div class={`p-2 rounded-md text-xs ${
         testResult.includes('成功') ? 'ops-status-success' : 'ops-status-error'
       }`}>
         {testResult}
       </div>
      {/if}

     {#if assetType === 'database'}
       <div>
         <label class={labelClass} for="database-type">
           数据库类型 <span class="ops-required">*</span>
         </label>
        <div class="flex gap-2">
        <select
          id="database-type"
          value={formData.dbType}
          on:change={event => selectDatabaseType(event.currentTarget.value)}
          class={inputClass}
        >
          {#each databaseTypeGroups as group}
            <optgroup label={group.label}>
              {#each group.types as db}
                <option value={db.value}>{db.label}</option>
              {/each}
            </optgroup>
          {/each}
         </select>
         <button type="button" class="shrink-0 px-3 ops-soft-button rounded-md text-xs" on:click={() => browsingTypes = true}>浏览类型</button>
         </div>
         {#if product?.driver || product?.note}
           <p class="mt-1 text-xs ops-help">{product.driver ? '复用 ' + (product.driver === 'mysql' ? 'MySQL' : 'PostgreSQL') + ' 驱动。' : ''}{product.note || ''}</p>
         {/if}
       </div>
       {#if selectedJDBCProfileMissing}
         <div class="p-2 rounded-md text-xs ops-status-error">
           请先在全局设置中安装 {selectedJDBCDriver.name} {selectedJDBCProfile.version} JDBC 驱动。
         </div>
       {/if}
	   {#if !isNativeDatabase && jdbcProfiles.length > 0}
		 <div>
		   <label class={labelClass} for="database-driver-profile">JDBC 驱动版本</label>
		   <select id="database-driver-profile" bind:value={formData.driverProfileID} class={inputClass}>
			 {#each jdbcProfiles as profile}
			   <option value={profile.id}>{profile.version}{profile.installed ? '' : '（未安装）'}</option>
			 {/each}
		   </select>
		 </div>
	   {/if}
     {/if}

     {#if showHostPortFields}
       <div class="grid grid-cols-3 gap-2">
         <div class="col-span-2">
           <label class={labelClass} for="connection-host">
             主机地址 <span class="ops-required">*</span>
           </label>
           <input
             type="text"
             id="connection-host"
             required
             bind:value={formData.host}
             placeholder="192.168.1.10 或 example.com"
             class={inputClass}
           />
         </div>
         <div>
           <label class={labelClass} for="connection-port">
             端口 <span class="ops-required">*</span>
           </label>
           <input
             type="text"
             id="connection-port"
             required
             bind:value={formData.port}
             placeholder={getDefaultPort()}
             class={inputClass}
           />
         </div>
       </div>
     {/if}

     {#if allowBlankPassword}
       <label class="flex items-center gap-2 text-xs ops-field-label">
         <input type="checkbox" class="accent-control" checked={authType === 'none'} on:change={event => {
           authType = event.currentTarget.checked ? 'none' : 'password';
           if (authType === 'none') {
             formData.password = '';
             formData.savePassword = false;
           }
           testResult = '';
         }} />
         使用空密码连接
       </label>
     {:else if formData.dbType === 'memcached'}
       <p class="ops-help">使用 Memcached 文本协议，仅支持无认证实例。</p>
     {:else if supportsAuthNone}
       <div>
         <div class={labelClass}>认证方式</div>
         <div class="flex gap-2">
           <button
             type="button"
             on:click={() => { authType = 'none'; formData.password = ''; formData.username = ''; testResult = ''; }}
             class={authChoiceClass(authType === 'none')}
           >
             <div class="text-xs font-medium">无</div>
           </button>
           <button
             type="button"
             on:click={() => { authType = 'password'; testResult = ''; }}
             class={authChoiceClass(authType === 'password')}
           >
             <div class="text-xs font-medium">密码</div>
           </button>
         </div>
         <p class="mt-0.5 text-[10px] ops-help">
           {#if formData.dbType === 'kafka' && authType === 'password'}
             仅支持 SASL/SCRAM-SHA-256，未启用 TLS。请填写对应的 Broker 监听端口。
           {:else if formData.dbType === 'rabbitmq' && authType === 'none'}
             使用 RabbitMQ 默认访客账号。自定义账号请选择「密码」。
           {:else if formData.dbType === 'opensearch'}
             使用 HTTPS 时请在主机名前填写 https://，端口单独填写。
           {:else}
             服务未开启认证时选择「无」。
           {/if}
         </p>
       </div>
     {/if}

      {#if showDatabaseUsernameFieldForForm}
        <div>
          <label class={labelClass} for="connection-username">
            用户名 {#if requiresDatabaseUsername}<span class="ops-required">*</span>{/if}
          </label>
          <input
            type="text"
            id="connection-username"
            required={requiresDatabaseUsername}
            bind:value={formData.username}
            autocapitalize="off"
            autocorrect="off"
            spellcheck={false}
            placeholder={supportsAuthNone && !requiresDatabaseUsername ? '可选' : 'root'}
            class={inputClass}
          />
        </div>
      {/if}

      {#if showDatabasePasswordFields}
        <div>
          <label class={labelClass} for="connection-password">
            密码 {#if requiresDatabasePassword}<span class="ops-required">*</span>{/if}
          </label>
          <div class="relative">
            {#if showPassword}
              <input
                type="text"
                id="connection-password"
                bind:value={formData.password}
                placeholder={requiresDatabasePassword ? '输入密码' : '可选，无密码可留空'}
                class={passwordInputClass}
              />
            {:else}
              <input
                type="password"
                id="connection-password"
                bind:value={formData.password}
                placeholder={requiresDatabasePassword ? '输入密码' : '可选，无密码可留空'}
                class={passwordInputClass}
              />
            {/if}
            <button
              type="button"
              on:click={() => showPassword = !showPassword}
              class="absolute right-2 top-1/2 transform -translate-y-1/2 p-1 ops-icon-inline rounded transition-colors"
            >
              {#if showPassword}
                <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                  <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M15 12a3 3 0 11-6 0 3 3 0 016 0z" />
                  <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M2.458 12C3.732 7.943 7.523 5 12 5c4.478 0 8.268 2.943 9.542 7-1.274 4.057-5.064 7-9.542 7-4.477 0-8.268-2.943-9.542-7z" />
                </svg>
              {:else}
                <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                  <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M13.875 18.825A10.05 10.05 0 0112 19c-4.478 0-8.268-2.943-9.543-7a9.97 9.97 0 011.563-3.029m5.858.908a3 3 0 114.243 4.243M9.878 9.878l4.242 4.242M9.88 9.88l-3.29-3.29m7.532 7.532l3.29 3.29M3 3l3.59 3.59m0 0A9.953 9.953 0 0112 5c4.478 0 8.268 2.943 9.543 7a10.025 10.025 0 01-4.132 5.411m0 0L21 21" />
                </svg>
              {/if}
            </button>
          </div>
        </div>

        <div class="flex items-center gap-1.5 cursor-pointer">
          <input type="checkbox" bind:checked={formData.savePassword} class="w-3.5 h-3.5 rounded accent-control" />
          <span class="text-xs ops-field-label">保存密码</span>
        </div>
      {/if}

      {#if assetType === 'database'}
       <div>
         <label class={labelClass} for="database-name">
           {isH2 ? 'H2 数据库名或路径' : isMongo ? '默认数据库（可选）' : localDatabase ? '数据库文件或 JDBC URL' : isOracleDatabase ? '服务名 / SID' : '数据库名'}
         </label>
         <div class="flex gap-2">
         <input
           type="text"
           id="database-name"
           bind:value={formData.database}
           placeholder={isH2 ? '~/test、mem:test 或 file:~/test' : isMongo ? '连接后选择数据库' : localDatabase ? '文件路径或 :memory:' : isOracleDatabase ? '例如：ORCL 或 pdb1' : product?.database || '例如：production_db'}
           class={inputClass}
         />
         {#if localDatabase || isH2}
           <button type="button" class="shrink-0 px-3 ops-soft-button rounded-md text-xs" on:click={selectDatabaseFile}>选择文件</button>
         {/if}
         </div>
         {#if isH2}
           <p class="mt-1 text-xs ops-help">TCP 填服务端库名或路径。本地文件填 file:~/test，连接时可能创建文件。内存库填 mem:test，最后一个连接断开后清空。</p>
         {:else if isMongo && authType === 'password'}
           <label class={labelClass + ' mt-2'} for="mongo-source">认证数据库（authSource）</label>
           <input id="mongo-source" class={inputClass} bind:value={formData.mongoAuthSource} placeholder="admin" />
         {:else if localDatabase}
           <p class="mt-1 text-xs ops-help">测试或连接时可能创建文件。使用 :memory: 时断开即清空。</p>
         {/if}
       </div>

       {#if isOracleDatabase}
         <div>
           <span class={labelClass}>Oracle 连接方式</span>
           <div class="grid grid-cols-2 overflow-hidden border rounded-md ops-input">
             <button type="button" class:ops-choice-active={formData.oracleConnectionMode === 'service'} class="px-3 py-1.5 text-xs border-r transition-colors" on:click={() => formData.oracleConnectionMode = 'service'}>服务名</button>
             <button type="button" class:ops-choice-active={formData.oracleConnectionMode === 'sid'} class="px-3 py-1.5 text-xs transition-colors" on:click={() => formData.oracleConnectionMode = 'sid'}>SID</button>
           </div>
           <p class="mt-0.5 text-[10px] ops-help">服务名使用 <code>host:port/service</code>；SID 使用 <code>host:port:SID</code>。</p>
         </div>
       {:else if isSQLServerDatabase}
         <div>
           <label class={labelClass} for="sqlserver-instance-name">实例名（可选）</label>
           <input type="text" id="sqlserver-instance-name" bind:value={formData.sqlServerInstanceName} placeholder="例如：SQLEXPRESS" class={inputClass} />
           <p class="mt-0.5 text-[10px] ops-help">命名实例通过 SQL Server JDBC 的 <code>instanceName</code> 参数连接。</p>
         </div>
       {/if}
     {/if}

      <div>
         <label class={labelClass} for="connection-group">
           分组
         </label>
         <div class="relative">
           <input
             type="text"
             id="connection-group"
             bind:value={groupSearchTerm}
             on:focus={toggleGroupDropdown}
             on:input={handleGroupSearchInput}
             on:keydown={handleGroupKeydown}
             on:blur={handleGroupBlur}
             placeholder="例如：生产环境 或 生产/华东"
             class={inputClass}
           />
           {#if showGroupDropdown && filteredGroups.length > 0}
             <div class="absolute z-50 mt-1 w-full ops-dropdown border rounded-md max-h-48 overflow-y-auto">
               {#each availableGroups as group, index (group)}
                 <button
                   type="button"
                   on:click={() => selectGroup(group)}
                   on:mouseover={() => selectedGroupIndex = index}
                   on:focus={() => selectedGroupIndex = index}
                   class={`w-full px-3 py-2 text-left text-xs cursor-pointer transition-colors ${
                     selectedGroupIndex === index
                       ? 'ops-dropdown-item-active'
                       : 'ops-dropdown-item'
                   }`}
                 >
                   {group}
                 </button>
               {/each}
               {#if availableGroups.length === 0}
                 <div class="px-3 py-2 text-xs ops-help">
                   没有匹配的分组
                 </div>
               {/if}
             </div>
           {/if}
         </div>
         <p class="mt-0.5 text-[10px] ops-help">支持多级目录，使用 <code>/</code> 分隔，例如 <code>生产/华东</code>。</p>
      </div>

     <div class="flex gap-2 pt-3">
       <button
         type="button"
         on:click={() => isOpen = false}
         class="px-3 py-1.5 ops-soft-button rounded-md text-xs font-medium transition-colors"
       >
         取消
       </button>
       <button
         type="button"
         on:click={handleTestConnection}
         disabled={testingConnection}
         class="px-3 py-1.5 ops-soft-button rounded-md text-xs font-medium transition-colors disabled:opacity-50 disabled:cursor-not-allowed"
       >
         {isTunnel ? '检查配置' : testingConnection ? '测试中...' : '测试连接'}
       </button>
        <button
          type="submit"
          disabled={savingConnection}
          class="flex-1 px-3 py-1.5 accent-gradient rounded-md text-xs font-medium transition-all shadow-sm disabled:opacity-50 disabled:cursor-not-allowed"
        >
          {savingConnection ? '保存中...' : (editingAsset ? '更新连接' : '添加连接')}
        </button>
     </div>
   </form>
   {/if}
</Dialog>
