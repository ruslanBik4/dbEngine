cmake_minimum_required(VERSION 3.16)
project(shop CXX)

set(CMAKE_CXX_STANDARD 17)
set(CMAKE_CXX_STANDARD_REQUIRED ON)

# SOCI with its SQLite backend (Debian/Ubuntu: libsoci-dev libboost-dev)
find_path(SOCI_INCLUDE soci/soci.h)
find_library(SOCI_CORE soci_core)
find_library(SOCI_SQLITE soci_sqlite3)

add_executable(shop main.cpp)
target_include_directories(shop PRIVATE ${SOCI_INCLUDE} ${SOCI_INCLUDE}/soci)
target_compile_options(shop PRIVATE -Wall -Wextra -Werror)
target_link_libraries(shop PRIVATE ${SOCI_CORE} ${SOCI_SQLITE} ${CMAKE_DL_LIBS})
