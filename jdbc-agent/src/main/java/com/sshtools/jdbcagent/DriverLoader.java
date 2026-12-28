package com.sshtools.jdbcagent;

import com.sshtools.jdbcagent.proto.DriverProfile;

import java.net.URL;
import java.net.URLClassLoader;
import java.nio.file.Path;
import java.sql.Driver;
import java.util.ArrayList;
import java.util.List;
import java.util.HashMap;
import java.util.Map;

public class DriverLoader {
    // H2 在驱动类加载器内维护命名内存库和已打开的文件。查询标签必须共享同版本的引擎。
    private final Map<List<String>, Driver> h2Drivers = new HashMap<>();

    public Driver load(DriverProfile profile) throws Exception {
        if (!"org.h2.Driver".equals(profile.getDriverClass())) {
            return createDriver(profile);
        }
        List<String> jars = List.copyOf(profile.getJarPathsList());
        synchronized (h2Drivers) {
            Driver driver = h2Drivers.get(jars);
            if (driver == null) {
                driver = createDriver(profile);
                h2Drivers.put(jars, driver);
            }
            return driver;
        }
    }

    private Driver createDriver(DriverProfile profile) throws Exception {
        List<URL> urls = new ArrayList<>();
        for (String jarPath : profile.getJarPathsList()) {
            urls.add(Path.of(jarPath).toUri().toURL());
        }
        ClassLoader parent = Thread.currentThread().getContextClassLoader();
        URLClassLoader loader = new URLClassLoader(urls.toArray(URL[]::new), parent);
        Class<?> driverClass = Class.forName(profile.getDriverClass(), true, loader);
        return (Driver) driverClass.getDeclaredConstructor().newInstance();
    }
}
